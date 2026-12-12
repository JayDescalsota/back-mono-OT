package middleware

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/clinicmanager/shared/logbuf"
)

// DebugLogsHandler serves the last N log entries as JSON. Designed for
// browser-based debugging when SSH is not practical.
func DebugLogsHandler(ring *logbuf.Ring) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		limit := 100
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 1000 {
				limit = n
			}
		}

		entries := ring.Last(limit)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(entries)
	}
}
