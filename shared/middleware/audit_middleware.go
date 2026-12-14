package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/clinicmanager/services/audit/db"
	"github.com/clinicmanager/services/audit/repository"
	"github.com/clinicmanager/shared/logbuf"
)

// AuditMiddleware intercepts mutation requests, captures request + response
// bodies, and writes them to the audit log asynchronously (no latency impact
// on the handler). It only triggers for GraphQL mutations — queries are
// excluded because they're read-only and typically high-volume.
//
// Placement in the middleware chain: AFTER withAuthContext (so x-user-id
// header is available), BEFORE other middlewares that might modify the response.
func AuditMiddleware(outbox *repository.Outbox, ring *logbuf.Ring) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Only audit POST /graphql mutations.
			if r.Method != http.MethodPost || r.URL.Path != "/graphql" {
				next.ServeHTTP(w, r)
				return
			}

			// Step 1: Capture request body FIRST.
			// Read context values from headers — these are set by upstream
			// middlewares (withAuthContext sets x-user-id; client sends
			// x-branch-id and x-app-id). We read from r.Header rather than
			// r.Context() because Tenant() creates a new request with a
			// modified context internally, and that never propagates back
			// to the original *http.Request held by this middleware.
			start := time.Now()
			userID := r.Header.Get("x-user-id")
			branchID := r.Header.Get("x-branch-id")
			appID := r.Header.Get("x-app-id")
			ip := remoteIP(r)

			// Read and capture the request body (up to 64 KB).
			reqBody, err := io.ReadAll(io.LimitReader(r.Body, 64_000))
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			r.Body.Close()

			// Restore the body so the downstream handler can read it.
			r.Body = io.NopCloser(bytes.NewReader(reqBody))

			// Step 2: Extract op name from the captured body.
			opName, isMut := mutationFieldFromBody(reqBody)

			// Step 3: Skip if it's not a mutation or we couldn't determine the name.
			if !isMut || opName == "" {
				next.ServeHTTP(w, r)
				return
			}

			// Step 4: Wrap response to capture the body.
			captured := NewBodyCapturingResponseWriter(w)

			// Step 5: Handle the request.
			next.ServeHTTP(captured, r)

			durationMs := time.Since(start).Milliseconds()

			// Step 6: Build and queue audit log row.
			// The stored copies are sanitized: credentials embedded in the payload
			// (e.g. a password in an inline mutation literal or a variables object)
			// are never written to the audit trail. For credential-handling ops
			// (createUser, acceptInvite, ...) the ENTIRE request + response is
			// replaced with a redaction marker instead. The raw body was already
			// restored onto r.Body above, so downstream handlers are unaffected.
			reqLog, respLog := auditBodies(opName, reqBody, captured.CapturedBody())
			row := db.NewActivityLog(
				userID,
				branchID,
				appID,
				ip,
				opName,
				r.Method+" "+r.URL.Path,
				reqLog,
				respLog,
				durationMs,
				captured.StatusCode(),
			)
			outbox.Log(row)

			// Also push to ring buffer for /debug/logs (metadata only).
			fields := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", captured.StatusCode(),
				"duration", time.Since(start).String(),
				"op", opName,
			}
			if userID != "" {
				fields = append(fields, "userId", userID)
			}
			ring.Push(logbuf.Entry{
				Time:    start,
				Level:   logbuf.LevelInfo,
				Message: "audit",
				Fields:  logbuf.FieldsKVs(fields...),
			})
		})
	}
}

// gqlRequestBody mirrors the JSON body a GraphQL client sends for a single
// operation. Clients may also send a JSON array of these (batching — Apollo
// Client does so by default), which mutationFieldFromBody handles separately.
type gqlRequestBody struct {
	Query         string         `json:"query"`
	OperationName string         `json:"operationName"`
	Variables     map[string]any `json:"variables"`
}

// mutationFieldFromBody returns the resolver field name(s) of a GraphQL
// mutation request body and whether the body contains a mutation at all.
// Single-operation bodies and batched (JSON array) bodies are both handled.
//
// The operation keyword decides — never the operation or field name — so
// every mutation is intercepted regardless of naming (createX,
// sendMessage, setRolePermissions, ...). Anonymous operations
// ("mutation { createX(...) { ... } }") and named ones
// ("mutation DoX { createX(...) { ... } }") both resolve to the field;
// aliases ("alias: createX") resolve to the real field name.
func mutationFieldFromBody(body []byte) (string, bool) {
	var req gqlRequestBody
	if err := json.Unmarshal(body, &req); err == nil {
		return mutationFieldReq(req)
	}
	// Batched body: a JSON array of operations (Apollo Client's default).
	var batch []gqlRequestBody
	if err := json.Unmarshal(body, &batch); err != nil || len(batch) == 0 {
		return "", false
	}
	var fields []string
	for _, op := range batch {
		field, isMut := mutationFieldReq(op)
		if !isMut {
			continue // queries/subscriptions in the batch carry nothing to audit
		}
		fields = append(fields, field)
	}
	if len(fields) == 0 {
		return "", false
	}
	return strings.Join(fields, "+"), true
}

// mutationFieldReq resolves the auditable field name of a single operation:
// the parsed mutation field, falling back to the client's operation name so
// unparseable mutations are still recorded.
func mutationFieldReq(req gqlRequestBody) (string, bool) {
	field, isMut := mutationField(req.Query)
	if !isMut {
		return "", false
	}
	if field == "" {
		if req.OperationName != "" {
			return req.OperationName, true
		}
		return "unknown", true
	}
	return field, true
}

// mutationField reports whether a GraphQL operation string is a mutation
// and, if so, its first resolver field. The keyword must come first
// (GraphQL keywords are lowercase, but matching is lenient); the field is
// read from the selection set, alias-aware.
func mutationField(query string) (string, bool) {
	rest := strings.TrimSpace(query)
	if rest == "" {
		return "", false
	}
	keyword := rest
	if i := strings.IndexAny(keyword, " \t\n\r({"); i != -1 {
		keyword = keyword[:i]
	}
	if !strings.EqualFold(keyword, "mutation") {
		return "", false
	}
	// Find the opening brace of the selection set, skipping the variable
	// definitions in parentheses.
	depth := 0
	start := -1
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case '{':
			if depth == 0 {
				start = i + 1
			}
		}
		if start != -1 {
			break
		}
	}
	if start == -1 || start >= len(rest) {
		return "", true
	}
	sel := strings.TrimSpace(rest[start:])
	name, rem := splitIdent(sel)
	if name == "" {
		return "", true
	}
	if rem = strings.TrimSpace(rem); strings.HasPrefix(rem, ":") {
		if field, _ := splitIdent(strings.TrimSpace(rem[1:])); field != "" {
			return field, true
		}
	}
	return name, true
}

// splitIdent reads a leading GraphQL identifier ([A-Za-z0-9_]+) and returns
// it with the remainder.
func splitIdent(s string) (string, string) {
	i := 0
	for i < len(s) && (s[i] == '_' ||
		(s[i] >= 'a' && s[i] <= 'z') ||
		(s[i] >= 'A' && s[i] <= 'Z') ||
		(s[i] >= '0' && s[i] <= '9')) {
		i++
	}
	return s[:i], s[i:]
}

// remoteIP extracts the real client IP from X-Forwarded-For or falls back
// to RemoteAddr. Handles the proxy case where Nginx sets X-Forwarded-For.
func remoteIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		ip := strings.TrimSpace(parts[0])
		if ip != "" {
			return ip
		}
	}
	ip := r.RemoteAddr
	if idx := strings.LastIndex(ip, ":"); idx != -1 {
		ip = ip[:idx]
	}
	return ip
}

var (
	// sensitiveKeyFragments: a JSON key whose lowercase form CONTAINS any of
	// these is treated as credential-like. Matching is deliberately
	// over-inclusive — "refreshToken", "passwordConfirm", "apiKey",
	// "Authorization" all match. Over-redacting a non-sensitive value is
	// safe; leaking a credential into the audit trail is not.
	sensitiveKeyFragments = []string{
		"password", "passwd", "pwd",
		"secret", "token", "credential", "auth",
		"apikey", "api_key", "access_key", "private_key", "signing_key",
		"encrypted_key", "nonce",
		"cvv", "cvc",
		"credit_card", "creditcard", "card_number", "cardnumber",
		"iban",
	}
	// sensitiveWordFragments must appear as whole word segments — not
	// embedded in a longer word — so short fragments don't over-match
	// (e.g. "pin" in "cardPin" and "pin" matches, "pin" in "shipping"
	// does not).
	sensitiveWordFragments = []string{"pin"}

	// sensitiveJWTRe matches a JWT (three base64url segments, header
	// starting with "eyJ"). Applied to string VALUES regardless of key, so
	// credentials passed as opaquely-named GraphQL variables (e.g.
	// variables.p) are still caught.
	sensitiveJWTRe = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`)
	// sensitivePairRe matches a credential-like key followed by ": \"value\""
	// in an inline string (e.g. a GraphQL query literal), tolerating escaped
	// quotes inside the value. Unanchored on the left on purpose, so compound
	// names ("refreshToken") still match their "token" tail.
	sensitivePairRe = regexp.MustCompile(`(?i)("?)(password|passwd|secret(?:[_-]?key)?|token|api[_-]?key|authorization|auth|credit[_-]?card|card[_-]?number|cvv|pin|(?:old|new)[_-]?password|password[_-]?confirm)("?)\s*:\s*"(?:[^"\\]|\\.)*"`)
)

// isSensitiveKey reports whether a JSON key names a credential-like field.
// Fragment list first (substring match), then word-segment list, where the
// fragment must sit at a word boundary: a non-letter neighbor, or a
// camelCase break (lowercase neighbor + uppercase fragment start/end).
// So "cardPin" and "pinCode" match, while "shipping" and "pine" do not.
func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, f := range sensitiveKeyFragments {
		if strings.Contains(lower, f) {
			return true
		}
	}
	for _, f := range sensitiveWordFragments {
		for i := 0; ; {
			idx := strings.Index(lower[i:], f)
			if idx == -1 {
				break
			}
			pos := i + idx
			before, after := byte(0), byte(0)
			if pos > 0 {
				before = key[pos-1]
			}
			if pos+len(f) < len(key) {
				after = key[pos+len(f)]
			}
			startsUpper := key[pos] >= 'A' && key[pos] <= 'Z'
			beforeOK := !(before >= 'a' && before <= 'z') || startsUpper
			afterOK := !(after >= 'a' && after <= 'z') // lowercase after = mid-word; uppercase after = camel break
			if beforeOK && afterOK {
				return true
			}
			i = pos + len(f)
		}
	}
	return false
}

// fullRedactOps lists credential-handling mutations whose request AND
// response payloads are replaced wholesale with the redaction marker instead
// of key-level sanitization — no partial values survive (passwords, invite
// tokens, returned refresh tokens, profile data adjacent to the secret, ...).
//
// Keep in sync with graph/schema.graphqls: a mutation lands here when any
// of its arguments/inputs or outputs carries a secret. (login,
// change-password, reset-password, forgot-password are REST endpoints, not
// GraphQL, so they never reach this middleware.)
var fullRedactOps = map[string]bool{
	"acceptInvite":       true, // password arg; returns refresh token
	"createUser":         true, // CreateUserInput.password
	"createPlatformUser": true, // CreatePlatformUserInput.password
}

// contentOps lists mutations whose "body" field carries chat message
// content. The value is ciphertext today (and plaintext for any legacy or
// injected message), but storing it at rest would duplicate the messages
// database into the audit trail — key-level redaction covers the wrapped
// E2EE keys and nonces; this covers the message payload itself.
var contentOps = map[string]bool{
	"sendMessage": true,
}

// carriesMessageContent reports whether a (possibly batched, "+"-joined)
// operation name includes a mutation that carries message content.
func carriesMessageContent(opName string) bool {
	for _, part := range strings.Split(opName, "+") {
		if contentOps[part] {
			return true
		}
	}
	return false
}

// auditBodies returns the request and response payloads to store for an
// audited mutation. Full-redact ops get the marker verbatim; everything
// else gets key-level + JWT sanitization, plus message-body redaction for
// ops that carry chat content.
func auditBodies(opName string, reqBody, respBody []byte) ([]byte, []byte) {
	if fullRedactOps[opName] {
		return []byte(`"[REDACTED]"`), []byte(`"[REDACTED]"`)
	}
	redactContent := carriesMessageContent(opName)
	return sanitizeBody(reqBody, redactContent), sanitizeBody(respBody, redactContent)
}

// sanitizeBody redacts credential-like values from a captured payload before
// it is stored. The payload shape is preserved — keys and non-sensitive
// values are kept, only credential-like values are replaced with
// "[REDACTED]". When redactContent is true, "body" values are redacted too.
//
// The body is parsed as JSON and walked recursively so both the "variables"
// object (JSON) and the embedded "query" string (GraphQL literals) are
// covered. If the body is not valid JSON we fall back to a direct regex
// over the raw bytes.
func sanitizeBody(body []byte, redactContent bool) []byte {
	if len(body) == 0 {
		return body
	}

	var decoded any
	if err := json.Unmarshal(body, &decoded); err == nil {
		sanitized := sanitizeValue(decoded, redactContent)
		if out, err := json.Marshal(sanitized); err == nil {
			return out
		}
	}

	// Fallback: raw regex over the body.
	out := sensitiveJWTRe.ReplaceAll(body, []byte("[REDACTED]"))
	return sensitivePairRe.ReplaceAll(out, []byte(`$1$2$3: "[REDACTED]"`))
}

func sanitizeValue(v any, redactContent bool) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if isSensitiveKey(k) || (redactContent && strings.EqualFold(k, "body")) {
				t[k] = "[REDACTED]"
				continue
			}
			t[k] = sanitizeValue(val, redactContent)
		}
		return t
	case []any:
		for i, val := range t {
			t[i] = sanitizeValue(val, redactContent)
		}
		return t
	case string:
		// Strings may embed credential-like assignments (e.g. passwords
		// inside a GraphQL query literal) — redact those inline. JWT-shaped
		// values are redacted regardless of key, since GraphQL variables
		// can carry credentials under any variable name.
		t = sensitiveJWTRe.ReplaceAllString(t, "[REDACTED]")
		return sensitivePairRe.ReplaceAllString(t, `$1$2$3: "[REDACTED]"`)
	default:
		return v
	}
}
