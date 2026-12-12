package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/clinicmanager/services/audit/repository"
	"github.com/clinicmanager/shared/logbuf"
	"github.com/clinicmanager/shared/logger"
)

// adminActivityHandler serves paginated query results from the audit log.
// Authenticated via JWT (same token as the frontend sends). Designed for
// admin tooling — does not require an admin role check yet, but the route
// is hidden behind /admin/ to signal its purpose.
func adminActivityHandler(outbox *repository.Outbox, ring *logbuf.Ring) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		q := repository.ActivityLogQuery{
			Limit:  50,
			Offset: 0,
		}

		if raw := r.URL.Query().Get("limit"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
				q.Limit = n
			}
		}
		if raw := r.URL.Query().Get("offset"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
				q.Offset = n
			}
		}
		if raw := r.URL.Query().Get("from"); raw != "" {
			if t, err := time.Parse(time.RFC3339, raw); err == nil {
				q.From = &t
			}
		}
		if raw := r.URL.Query().Get("to"); raw != "" {
			if t, err := time.Parse(time.RFC3339, raw); err == nil {
				q.To = &t
			}
		}
		q.UserID = stringPtr(r.URL.Query().Get("userId"))

		logs, err := outbox.ListActivityLogs(r.Context(), q)
		if err != nil {
			logger.Error(r.Context(), "admin: failed to query activity logs", "error", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(logs)

		// Push to ring buffer for /debug/logs visibility.
		fields := []any{
			"method", "GET",
			"path", "/admin/activity",
			"count", len(logs),
		}
		ring.Push(logbuf.Entry{
			Time:    time.Now(),
			Level:   logbuf.LevelInfo,
			Message: "admin:activity",
			Fields:  logbuf.FieldsKVs(fields...),
		})
	}
}

func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
