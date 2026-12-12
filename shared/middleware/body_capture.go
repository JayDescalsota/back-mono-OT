package middleware

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
)

// BodyCapturingResponseWriter wraps an http.ResponseWriter and captures the
// full body that gets written. It still forwards all writes to the real
// ResponseWriter so the client gets the response normally.
type BodyCapturingResponseWriter struct {
	http.ResponseWriter
	statusCode int
	buf        bytes.Buffer
}

// NewBodyCapturingResponseWriter creates a wrapper that captures the body
// and the status code written by the handler.
func NewBodyCapturingResponseWriter(w http.ResponseWriter) *BodyCapturingResponseWriter {
	return &BodyCapturingResponseWriter{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
	}
}

func (bw *BodyCapturingResponseWriter) WriteHeader(code int) {
	bw.statusCode = code
	bw.ResponseWriter.WriteHeader(code)
}

func (bw *BodyCapturingResponseWriter) Write(p []byte) (int, error) {
	bw.buf.Write(p)
	return bw.ResponseWriter.Write(p)
}

// CapturedBody returns the bytes that were written to the response.
func (bw *BodyCapturingResponseWriter) CapturedBody() []byte {
	return bw.buf.Bytes()
}

// StatusCode returns the status code written by the handler.
func (bw *BodyCapturingResponseWriter) StatusCode() int {
	return bw.statusCode
}

var (
	_ http.ResponseWriter = (*BodyCapturingResponseWriter)(nil)
	_ http.Flusher        = (*BodyCapturingResponseWriter)(nil)
)

func (bw *BodyCapturingResponseWriter) Flush() {
	if f, ok := bw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (bw *BodyCapturingResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := bw.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

// ReadBody reads up to maxBytes from r, then returns a new ReadCloser that
// replays those bytes (so the downstream handler still sees the original
// request body). Callers must assign the returned io.ReadCloser back to
// r.Body before calling next.ServeHTTP.
func ReadBody(r io.ReadCloser, maxBytes int) ([]byte, io.ReadCloser, error) {
	limited := io.LimitReader(r, int64(maxBytes))
	body, err := io.ReadAll(limited)
	if err != nil {
		return nil, nil, err
	}
	r.Close()
	if len(body) == 0 {
		return nil, io.NopCloser(bytes.NewReader(nil)), nil
	}
	return body, io.NopCloser(bytes.NewReader(body)), nil
}
