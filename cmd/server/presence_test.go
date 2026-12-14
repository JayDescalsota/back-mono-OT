package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	sharedCtx "github.com/clinicmanager/shared/context"
	"github.com/redis/go-redis/v9"
)

// presenceTestRedis dials a local Redis for the happy-path tests. It skips
// when none is reachable (unit environments without infrastructure), so the
// auth-only tests below are the ones that always run.
func presenceTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() { _ = client.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		t.Skipf("no local redis for presence tests: %v", err)
	}
	return client
}

func presenceAuthedRequest(method, target string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	return req.WithContext(sharedCtx.SetUserID(req.Context(), "user-1"))
}

func TestPresenceRequiresAuthentication(t *testing.T) {
	// No user in context: both endpoints refuse, before Redis is touched.
	heartbeat := presenceHeartbeatHandler(nil)
	recorder := httptest.NewRecorder()
	heartbeat.ServeHTTP(recorder, httptest.NewRequest("POST", "/presence/heartbeat", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("heartbeat without auth should be 401, got %d", recorder.Code)
	}

	online := presenceOnlineHandler(nil)
	recorder = httptest.NewRecorder()
	online.ServeHTTP(recorder, httptest.NewRequest("GET", "/presence/online?ids=user-1", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("online check without auth should be 401, got %d", recorder.Code)
	}
}

func TestPresenceHeartbeatAndOnlineRoundTrip(t *testing.T) {
	redisClient := presenceTestRedis(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_ = redisClient.Del(ctx, presenceKeyPrefix+"user-1", presenceKeyPrefix+"user-2").Err()
	})

	heartbeat := presenceHeartbeatHandler(redisClient)
	recorder := httptest.NewRecorder()
	heartbeat.ServeHTTP(recorder, presenceAuthedRequest("POST", "/presence/heartbeat"))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("heartbeat should be 204, got %d", recorder.Code)
	}

	online := presenceOnlineHandler(redisClient)
	recorder = httptest.NewRecorder()
	online.ServeHTTP(recorder, presenceAuthedRequest("GET", "/presence/online?ids=user-1,user-2,user-1,"))
	if recorder.Code != http.StatusOK {
		t.Fatalf("online check should be 200, got %d", recorder.Code)
	}
	var body struct {
		Online []string `json:"online"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Online) != 1 || body.Online[0] != "user-1" {
		t.Fatalf("expected only the heartbeating user online, got %v", body.Online)
	}
}
