package resolverlog

import (
	"context"
	"strings"
	"time"

	sharedCtx "github.com/clinicmanager/shared/context"
	"github.com/clinicmanager/shared/logbuf"
)

// Logger is a minimal struct that tracks per-request duration and emits
// a log entry when the resolver finishes. It can be called manually by
// resolver code, or used as an AOP wrapper around query/mutation resolvers.
type Logger struct {
	ring *logbuf.Ring
}

// New creates a new Logger tied to the shared ring buffer.
func New(ring *logbuf.Ring) *Logger {
	return &Logger{ring: ring}
}

// Wrap records how long the wrapped function takes, then pushes an entry
// to the ring buffer with operation details.
func (l *Logger) Wrap(ctx context.Context, opName string, fn func() error) error {
	start := time.Now()
	err := fn()
	duration := time.Since(start)

	fields := []any{
		"op", opName,
		"duration", duration.String(),
	}
	if err != nil {
		fields = append(fields, "error", err.Error())
	}

	userID := sharedCtx.UserIDFromCtx(ctx)
	if userID != "" {
		fields = append(fields, "userId", userID)
	}

	tenantID := sharedCtx.TenantIDFromCtx(ctx)
	if tenantID != "" {
		fields = append(fields, "tenantId", tenantID)
	}

	lvl := logbuf.LevelInfo
	if err != nil {
		lvl = logbuf.LevelError
	}

	l.ring.Push(logbuf.Entry{
		Time:    start,
		Level:   lvl,
		Message: "resolver:" + sanitizeOp(opName),
		Fields:  logbuf.FieldsKVs(fields...),
	})

	return err
}

// sanitizeOp strips trailing type names to keep logs readable:
// "mutationResolver.createUser" → "createUser".
func sanitizeOp(op string) string {
	for _, prefix := range []string{"mutationResolver.", "queryResolver."} {
		if len(op) > len(prefix) && strings.HasPrefix(op, prefix) {
			return op[len(prefix):]
		}
	}
	return op
}
