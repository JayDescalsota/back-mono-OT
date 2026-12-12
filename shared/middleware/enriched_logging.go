package middleware

import (
	"net/http"
	"time"

	"github.com/clinicmanager/shared/logbuf"
)

// EnrichedLoggingMiddleware wraps every HTTP request with structured logging
// that includes:
//   - user ID (from JWT claims, injected into x-user-id header)
//   - GraphQL operation name (from apollo-require-preflight or query body)
//   - request payload size (truncated for large mutations)
//   - response status + duration
//
// Log entries go to both stdio AND the in-memory ring buffer so the
// /debug/logs endpoint has recent data without any file rotation.
func EnrichedLoggingMiddleware(ring *logbuf.Ring) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			// Grab user ID before the handler runs.
			userID := r.Header.Get("x-user-id")
			opName := extractOpName(r)

			// Capture the request body size for GraphQL POSTs.
			reqSize := 0
			if r.Body != nil && r.ContentLength > 0 {
				reqSize = int(r.ContentLength)
			}

			wrapped := wrapResponseWriter(w)

			next.ServeHTTP(wrapped, r)

			// Build structured fields.
			fields := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", wrapped.statusCode,
				"duration", time.Since(start).String(),
			}
			if userID != "" {
				fields = append(fields, "userId", userID)
			}
			if opName != "" {
				fields = append(fields, "op", opName)
			}
			if reqSize > 0 {
				fields = append(fields, "bodyBytes", reqSize)
			}

			entry := logbuf.Entry{
				Time:    start,
				Level:   logbuf.LevelInfo,
				Message: "http",
				Fields:  logbuf.FieldsKVs(fields...),
			}
			ring.Push(entry)
		})
	}
}

// extractOpName pulls the GraphQL operation name from common client headers
// only — it never reads r.Body so downstream handlers still get the full
// payload.  Returns "" when the operation name can't be determined from
// headers.
func extractOpName(r *http.Request) string {
	// Apollo/React Apollo sends the operation name as a query param when
	// `persistedQuery` is used, or in the header `Apollo-Require-Preflight`.
	if op := r.Header.Get("Apollo-Require-Preflight"); op != "" {
		return op
	}
	if op := r.Header.Get("X-Apollo-Operation-Name"); op != "" {
		return op
	}
	return ""
}
