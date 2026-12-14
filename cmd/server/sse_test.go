package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clinicmanager/shared/middleware"
	"github.com/golang-jwt/jwt/v5"
)

const sseTestSecret = "test-secret"

// sseTestToken signs a JWT the same shape the auth service issues.
func sseTestToken(t *testing.T, userID string) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, authClaims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(sseTestSecret))
	if err != nil {
		t.Fatalf("signing test token: %v", err)
	}
	return token
}

type sseTestResponseWriter struct {
	*httptest.ResponseRecorder
	writeDeadline time.Time
	readDeadline  time.Time
}

func (w *sseTestResponseWriter) SetWriteDeadline(deadline time.Time) error {
	w.writeDeadline = deadline
	return nil
}

func (w *sseTestResponseWriter) SetReadDeadline(deadline time.Time) error {
	w.readDeadline = deadline
	return nil
}

func TestSSEHandlerClearsWriteTimeoutAndFlushesConnection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest("GET", "/sse/messages?userId=test-user&token="+sseTestToken(t, "test-user"), nil).WithContext(ctx)
	response := &sseTestResponseWriter{ResponseRecorder: httptest.NewRecorder()}
	handler := middleware.LoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sseHandler(w, r, nil, sseTestSecret)
	}))

	handler.ServeHTTP(response, request)

	if !response.writeDeadline.IsZero() {
		t.Fatalf("expected write deadline to be cleared, got %v", response.writeDeadline)
	}
	// The server's ReadTimeout would otherwise close the stream after 10s.
	if !response.readDeadline.IsZero() {
		t.Fatalf("expected read deadline to be cleared, got %v", response.readDeadline)
	}
	if response.Code != 200 {
		t.Fatalf("expected status 200, got %d", response.Code)
	}
	if !strings.Contains(response.Body.String(), ": connected\n\n") {
		t.Fatalf("expected an initial SSE connection comment, got %q", response.Body.String())
	}
}

func TestSSEHandlerRejectsUnauthenticatedAndMismatchedStreams(t *testing.T) {
	cases := []struct {
		name   string
		url    string
		header string
		want   int
	}{
		{
			name: "missing token",
			url:  "/sse/messages?userId=test-user",
			want: http.StatusUnauthorized,
		},
		{
			name: "invalid token",
			url:  "/sse/messages?userId=test-user&token=not-a-jwt",
			want: http.StatusUnauthorized,
		},
		{
			name: "userId does not match token",
			url:  "/sse/messages?userId=victim&token=" + sseTestToken(t, "test-user"),
			want: http.StatusForbidden,
		},
		{
			name:   "Authorization header accepted",
			url:    "/sse/messages?userId=test-user",
			header: "Bearer " + sseTestToken(t, "test-user"),
			want:   http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// A cancelled context ends the stream loop immediately after
			// auth, so the nil Redis client is never touched.
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			request := httptest.NewRequest("GET", tc.url, nil).WithContext(ctx)
			if tc.header != "" {
				request.Header.Set("Authorization", tc.header)
			}
			response := &sseTestResponseWriter{ResponseRecorder: httptest.NewRecorder()}
			sseHandler(response, request, nil, sseTestSecret)

			if response.Code != tc.want {
				t.Fatalf("expected status %d, got %d (body %q)", tc.want, response.Code, response.Body.String())
			}
		})
	}
}
