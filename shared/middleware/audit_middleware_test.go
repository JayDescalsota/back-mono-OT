package middleware

import (
	"strings"
	"testing"
)

func TestMutationFieldFromBody(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		wantField string
		wantMut   bool
	}{
		{
			name:      "named mutation resolves the field not the operation name",
			body:      `{"query":"mutation CreateBranchHours($input: BranchHoursInput!) { createBranchHours(input: $input) { id } }","variables":{"input":{}},"operationName":"CreateBranchHours"}`,
			wantField: "createBranchHours",
			wantMut:   true,
		},
		{
			name:      "anonymous mutation",
			body:      `{"query":"mutation { deleteGoal(id: \"1\") }","variables":{}}`,
			wantField: "deleteGoal",
			wantMut:   true,
		},
		{
			name:      "aliased field resolves to the real field",
			body:      `{"query":"mutation Foo { alias: sendMessage(input: {}) { id } }","operationName":"Foo"}`,
			wantField: "sendMessage",
			wantMut:   true,
		},
		{
			name:      "multiline mutation with variables block",
			body:      "{\"query\":\"mutation SetHours(\\n  $days: [PractitionerDayInput!]!\\n) {\\n  setPractitionerHours(practitioner_id: \\\"x\\\", days: $days) { id }\\n}\",\"operationName\":\"SetHours\"}",
			wantField: "setPractitionerHours",
			wantMut:   true,
		},
		{
			name:      "plain query is not a mutation",
			body:      `{"query":"query GetThreads { threadsByParticipant { id } }","operationName":"GetThreads"}`,
			wantField: "",
			wantMut:   false,
		},
		{
			name:      "shorthand query is not a mutation",
			body:      `{"query":"{ branch(id: \"1\") { id } }"}`,
			wantField: "",
			wantMut:   false,
		},
		{
			name:      "subscription is not a mutation",
			body:      `{"query":"subscription OnMsg { messageAdded { id } }"}`,
			wantField: "",
			wantMut:   false,
		},
		{
			name:      "non-JSON body is skipped",
			body:      `not json at all`,
			wantField: "",
			wantMut:   false,
		},
		{
			name:      "unparseable mutation still logs with operation name fallback",
			body:      `{"query":"mutation","operationName":"WeirdOp"}`,
			wantField: "WeirdOp",
			wantMut:   true,
		},
		{
			// Apollo Client 4 sends a JSON array even for a single pending
			// operation — the wire format of the real frontend.
			name:      "Apollo batched single-operation array",
			body:      `[{"operationName":"UpdateUser","extensions":{"clientLibrary":{"name":"@apollo/client","version":"4.2.7"}},"query":"mutation UpdateUser($id: ID!, $input: UpdateUserInput!) {\n  updateUser(id: $id, input: $input) {\n    id\n    email\n    isActive\n    __typename\n  }\n}","variables":{"id":"e8f7c570-8218-4d7b-9238-b90211e294e9","input":{"isActive":true}}}]`,
			wantField: "updateUser",
			wantMut:   true,
		},
		{
			name:      "batched array with mixed query and mutation joins mutation fields",
			body:      `[{"query":"{ branch(id: \"1\") { id } }"},{"query":"mutation { deleteGoal(id: \"1\") { id } }"}]`,
			wantField: "deleteGoal",
			wantMut:   true,
		},
		{
			name:      "batched array with only queries is not a mutation",
			body:      `[{"query":"{ threadsByParticipant { id } }"},{"query":"{ branch(id: \"1\") { id } }"}]`,
			wantField: "",
			wantMut:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			field, isMut := mutationFieldFromBody([]byte(tc.body))
			if isMut != tc.wantMut || field != tc.wantField {
				t.Fatalf("got (%q, %v), want (%q, %v)", field, isMut, tc.wantField, tc.wantMut)
			}
		})
	}
}

func TestMutationFieldVerbs(t *testing.T) {
	// Every verb family in the schema must be intercepted — the old
	// prefix allowlist missed most of these.
	fields := []string{
		"sendMessage", "setRolePermissions", "removeParticipant",
		"assignUserToBranch", "upsertProfile", "startAppointment",
		"inviteUser", "markThreadRead", "registerPublicKey",
		"holdAppointmentFunds", "releaseAppointmentFunds",
		"saveFormTemplate", "submitFormTemplate", "publishFormTemplate",
		"addParticipant", "acceptInvite", "completeAppointment",
		"reactivatePatient", "resendInvite", "seedBranchDefaults",
		"archiveFormTemplate", "inactivatePatient", "generateSlots",
	}
	for _, f := range fields {
		got, isMut := mutationField("mutation Op { " + f + "(input: {}) { id } }")
		if !isMut || got != f {
			t.Fatalf("field %q: got (%q, %v)", f, got, isMut)
		}
	}
}

// TestSanitizeBodyRedaction asserts credentials never survive sanitization,
// whether they ride in JSON keys (variables object), compound key names,
// JWT-shaped values under opaque variable names, or inline query literals.
func TestSanitizeBodyRedaction(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		forbidden []string // substrings that must NOT appear in output
		required  []string // substrings that MUST appear in output
	}{
		{
			name:      "exact password key in variables",
			body:      `{"query":"mutation($i: CreateUserInput!){createUser(input:$i){id}}","variables":{"i":{"email":"a@b.c","password":"S3cretPW"}}}`,
			forbidden: []string{"S3cretPW"},
			required:  []string{"[REDACTED]", "a@b.c"},
		},
		{
			name:      "compound token keys redacted (the refreshToken gap)",
			body:      `{"data":{"acceptInvite":{"refreshToken":"jwt-refresh","accessToken":"jwt-access","resetToken":"jwt-reset","token":"tok"}}}`,
			forbidden: []string{"jwt-refresh", "jwt-access", "jwt-reset", `"tok"`},
			required:  []string{`"refreshToken":"[REDACTED]"`, `"accessToken":"[REDACTED]"`, `"resetToken":"[REDACTED]"`},
		},
		{
			name:      "JWT value redacted under opaque variable name (the $p gap)",
			body:      `{"variables":{"p":"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0QsQ8U0"}}`,
			forbidden: []string{"eyJhbGciOiJIUzI1NiJ9"},
			required:  []string{`"p":"[REDACTED]"`},
		},
		{
			name:      "pin as word segment redacted, shipping untouched",
			body:      `{"cardPin":"1234","shipping":"expedite","pin":"9999"}`,
			forbidden: []string{"1234", "9999"},
			required:  []string{`"shipping":"expedite"`},
		},
		{
			name:      "password inside inline query literal",
			body:      `{"query":"mutation { acceptInvite(token: \"t\", name: \"N\", password: \"InlinePW\") { token } }"}`,
			forbidden: []string{"InlinePW"},
			required:  []string{"[REDACTED]"},
		},
		{
			name:      "nested arrays and objects",
			body:      `{"data":{"users":[{"apiKey":"k1"},{"password":"pw"}]}}`,
			forbidden: []string{"k1", `"pw"`},
			required:  []string{`"apiKey":"[REDACTED]"`, `"password":"[REDACTED]"`},
		},
		{
			name:      "non-JSON fallback still redacts",
			body:      `password: "rawpw" api_key="k2"`,
			forbidden: []string{"rawpw"},
			required:  []string{"[REDACTED]"},
		},
		{
			name:     "benign payload preserved",
			body:     `{"variables":{"firstName":"Ada","phone":"555"}}`,
			required: []string{`"firstName":"Ada"`, `"phone":"555"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := string(sanitizeBody([]byte(tc.body), false))
			for _, f := range tc.forbidden {
				if strings.Contains(out, f) {
					t.Fatalf("forbidden %q present in output: %s", f, out)
				}
			}
			for _, r := range tc.required {
				if !strings.Contains(out, r) {
					t.Fatalf("required %q missing from output: %s", r, out)
				}
			}
		})
	}
}

// TestAuditBodiesFullRedaction asserts credential-handling ops store no
// payload content at all — both bodies replaced verbatim by the marker —
// while other ops still go through key-level sanitization.
func TestAuditBodiesFullRedaction(t *testing.T) {
	req := []byte(`{"query":"mutation($i: CreateUserInput!){createUser(input:$i){id}}","variables":{"i":{"email":"a@b.c","password":"S3cretPW"}}}`)
	resp := []byte(`{"data":{"createUser":{"id":"1","email":"a@b.c","refreshToken":"eyJhbGciOiJIUzI1NiJ9.eyJhIn0.b"}}}`)

	for _, op := range []string{"acceptInvite", "createUser", "createPlatformUser"} {
		gotReq, gotResp := auditBodies(op, req, resp)
		if string(gotReq) != `"[REDACTED]"` || string(gotResp) != `"[REDACTED]"` {
			t.Fatalf("op %q: expected verbatim redaction, got req=%s resp=%s", op, gotReq, gotResp)
		}
	}

	// A non-redact op keeps sanitized (not wholesale-redacted) bodies.
	gotReq, gotResp := auditBodies("upsertProfile", req, []byte(`{"data":{"x":{"password":"p","name":"N"}}}`))
	if !strings.Contains(string(gotReq), `"email":"a@b.c"`) || strings.Contains(string(gotReq), "S3cretPW") {
		t.Fatalf("non-redact op request body wrong: %s", gotReq)
	}
	if !strings.Contains(string(gotResp), `"name":"N"`) || strings.Contains(string(gotResp), `"password":"p"`) {
		t.Fatalf("non-redact op response body wrong: %s", gotResp)
	}
}

// TestAuditBodiesE2EERedaction asserts that E2EE material never reaches the
// audit trail: wrapped thread keys and nonces are redacted by key name for
// every op, and the message "body" is redacted for sendMessage (including
// inside batched operations) while other ops keep their body values.
func TestAuditBodiesE2EERedaction(t *testing.T) {
	createReq := []byte(`{"query":"mutation($i: ThreadInput!){createThread(input:$i){id}}","variables":{"i":{"title":"Chat","keys":[{"user_id":"u1","encrypted_key":"WRAPPED"},{"user_id":"u2","encrypted_key":"WRAPPED2"}]}}}`)
	if out := string(mustAuditBodies(t, "createThread", createReq, nil)); strings.Contains(out, "WRAPPED") {
		t.Fatalf("wrapped thread key leaked into audit log: %s", out)
	}

	sendReq := []byte(`{"query":"mutation($i: MessageInput!){sendMessage(input:$i){id}}","variables":{"i":{"thread_id":"t1","body":"CIIPHERT3XT","nonce":"Tk9OQ1E="}}}`)
	gotReq, gotResp := auditBodies("sendMessage", sendReq, []byte(`{"data":{"sendMessage":{"id":"m1","body":"CIIPHERT3XT","nonce":"Tk9OQ1Q="}}}`))
	if strings.Contains(string(gotReq), "CIIPHERT3XT") || strings.Contains(string(gotReq), "Tk9OQ1Q=") {
		t.Fatalf("message body/nonce leaked into audit log: %s", gotReq)
	}
	if strings.Contains(string(gotResp), "CIIPHERT3XT") || strings.Contains(string(gotResp), "Tk9OQ1Q=") {
		t.Fatalf("message body/nonce leaked into audit response: %s", gotResp)
	}

	// Batched ops redact content when any member carries message content.
	batched, _ := auditBodies("sendMessage+markThreadRead", sendReq, nil)
	if strings.Contains(string(batched), "CIIPHERT3XT") {
		t.Fatalf("batched sendMessage body leaked: %s", batched)
	}

	// A non-message op keeps its body value (e.g. template body).
	other := []byte(`{"variables":{"body":"template content"}}`)
	if out := string(mustAuditBodies(t, "saveFormTemplate", other, nil)); !strings.Contains(out, "template content") {
		t.Fatalf("non-message op body should be preserved, got: %s", out)
	}
}

func mustAuditBodies(t *testing.T, op string, req, resp []byte) []byte {
	t.Helper()
	gotReq, _ := auditBodies(op, req, resp)
	return gotReq
}
