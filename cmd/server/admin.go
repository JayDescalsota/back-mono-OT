package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/clinicmanager/services/audit/repository"
	userservice "github.com/clinicmanager/services/user/service"
	"github.com/clinicmanager/shared/logbuf"
	"github.com/clinicmanager/shared/logger"
	sharedresp "github.com/clinicmanager/shared/response"
)

// adminActivityHandler serves paginated query results from the audit log.
// Authenticated via JWT AND restricted to the super_admin app role (checked
// against the database via RequireSuperAdmin, never the JWT) — the activity
// log spans every tenant, so any authenticated user must not read it.
func adminActivityHandler(outbox *repository.Outbox, ring *logbuf.Ring, users *userservice.UserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		if err := users.RequireSuperAdmin(r.Context()); err != nil {
			var rerr *sharedresp.Error
			status := http.StatusForbidden
			if errors.As(err, &rerr) && rerr.Code == "UNAUTHORIZED" {
				status = http.StatusUnauthorized
			}
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]any{"error": err.Error()})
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
