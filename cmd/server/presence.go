package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	sharedCtx "github.com/clinicmanager/shared/context"
	"github.com/redis/go-redis/v9"
)

// This file holds the "who's online" presence feature.
//
// How it works, in plain terms:
//  1. Every logged-in browser POSTs /presence/heartbeat every 30 seconds
//     while the app is open. The handler records presence:user:<id> in Redis
//     with a 90-second TTL, so three missed beats (~offline, closed laptop,
//     dead tab) flips the user to offline without any disconnect hook.
//  2. Chat surfaces GET /presence/online?ids=a,b,c to learn which of the
//     people on screen are currently online, and poll it on the same cadence.
//
// Both endpoints need a valid JWT (wrapped with withAuthContext like the
// admin route). The online endpoint only answers about the IDs it is asked
// about — it never enumerates everyone who is online — and the frontend only
// ever queries staff rows, so patients/guardians get no presence indicator.
const (
	presenceKeyPrefix = "presence:user:"
	// presenceTTL is ~3x the frontend heartbeat interval: a couple of missed
	// beats (flaky network) keep you online; a closed tab ages out quickly.
	presenceTTL = 90 * time.Second
	// presenceMaxIDs caps how many IDs one online check can ask about.
	presenceMaxIDs = 200
)

// presenceHeartbeatHandler records the caller as online. The user ID comes
// from the verified JWT — callers cannot report presence for anyone else.
func presenceHeartbeatHandler(redisClient *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		userID := sharedCtx.UserIDFromCtx(r.Context())
		if userID == "" {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		if redisClient == nil {
			http.Error(w, "presence unavailable", http.StatusServiceUnavailable)
			return
		}
		if err := redisClient.Set(r.Context(), presenceKeyPrefix+userID, time.Now().Unix(), presenceTTL).Err(); err != nil {
			http.Error(w, "could not record presence", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// presenceOnlineHandler reports which of the requested user IDs are currently
// online. Authentication is required, but any logged-in user may ask about
// anyone — the frontend only asks about staff shown in chat surfaces.
func presenceOnlineHandler(redisClient *redis.Client) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if sharedCtx.UserIDFromCtx(r.Context()) == "" {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		if redisClient == nil {
			http.Error(w, "presence unavailable", http.StatusServiceUnavailable)
			return
		}

		var ids []string
		seen := make(map[string]struct{})
		for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
			if len(ids) >= presenceMaxIDs {
				break
			}
		}

		online := []string{}
		if len(ids) > 0 {
			keys := make([]string, len(ids))
			for i, id := range ids {
				keys[i] = presenceKeyPrefix + id
			}
			values, err := redisClient.MGet(r.Context(), keys...).Result()
			if err != nil {
				http.Error(w, "could not check presence", http.StatusInternalServerError)
				return
			}
			for i, v := range values {
				if v != nil {
					online = append(online, ids[i])
				}
			}
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"online": online})
	}
}
