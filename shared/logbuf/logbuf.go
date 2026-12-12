// Package logbuf provides an in-memory ring buffer of structured log entries.
// The /debug/logs endpoint reads from it so admins can view recent logs
// without SSH-ing into containers.
package logbuf

import (
	"fmt"
	"sync"
	"time"
)

// Entry is one structured log record written to the ring buffer.
type Entry struct {
	Time    time.Time `json:"time"`
	Level   Level     `json:"level"`
	Message string    `json:"msg"`
	Fields  []string  `json:"fields,omitempty"` // flat key=value pairs
}

// Ring is a thread-safe bounded ring buffer.
type Ring struct {
	mu    sync.Mutex
	buf   []Entry
	size  int
	head  int // index of oldest entry
	count int
}

// New creates a ring buffer that holds at most `capacity` entries.
func New(capacity int) *Ring {
	return &Ring{buf: make([]Entry, capacity), size: capacity}
}

// Push appends an entry; if the ring is full the oldest is overwritten.
func (r *Ring) Push(e Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.count == r.size {
		// ring full — overwrite oldest
		r.buf[r.head] = e
		r.head = (r.head + 1) % r.size
	} else {
		idx := (r.head + r.count) % r.size
		r.buf[idx] = e
		r.count++
	}
}

// Last returns the most recent `n` entries, newest first.
func (r *Ring) Last(n int) []Entry {
	r.mu.Lock()
	defer r.mu.Unlock()

	if n > r.count {
		n = r.count
	}
	if n == 0 {
		return nil
	}

	result := make([]Entry, 0, n)
	for i := 0; i < n; i++ {
		idx := (r.head + r.count - 1 - i) % r.size
		// handle negative modulo
		if idx < 0 {
			idx += r.size
		}
		result = append(result, r.buf[idx])
	}
	return result
}

// Level is the log severity.
type Level string

const (
	LevelInfo  Level = "INFO"
	LevelWarn  Level = "WARN"
	LevelError Level = "ERROR"
	LevelDebug Level = "DEBUG"
)

// Flush turns a flat key=value map into a single "fields" string like
// "key1=val1 key2=val2". Only non-empty values are included.
func FieldsKVs(fields ...any) []string {
	var out []string
	for i := 0; i < len(fields); i += 2 {
		k := fmt.Sprintf("%v", fields[i])
		v := ""
		if i+1 < len(fields) {
			v = fmt.Sprintf("%v", fields[i+1])
		}
		out = append(out, k+"="+v)
	}
	return out
}
