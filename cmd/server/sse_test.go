package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/clinicmanager/shared/middleware"
)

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
	request := httptest.NewRequest("GET", "/sse/messages?userId=test-user", nil).WithContext(ctx)
	response := &sseTestResponseWriter{ResponseRecorder: httptest.NewRecorder()}
	handler := middleware.LoggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sseHandler(w, r, nil)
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
