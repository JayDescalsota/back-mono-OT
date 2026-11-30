package main

// Realtime notification stream: GET /sse/notifications?userId=…
//
// Every saved notification is appended to the "notifications:events" Redis
// stream by the notification service. This loop waits on that stream and
// forwards only the payloads addressed to the calling user, so the bell can
// update the moment an appointment or message event happens.

import (
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	notificationservice "github.com/clinicmanager/services/notification/service"
)

// redisBlockMillis keeps each blocked read well inside the client's read
// deadline (3s) so the reply wins the race and the stream stays open.
const redisBlockMillis = 2000

// isTimeout reports socket read timeouts, which are a normal wake-up for a
// blocked stream read.
func isTimeout(err error) bool {
	type timeout interface{ Timeout() bool }
	if t, ok := err.(timeout); ok {
		return t.Timeout()
	}
	return false
}

func notificationSSEHandler(w http.ResponseWriter, r *http.Request, redisClient *redis.Client) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	userID := r.URL.Query().Get("userId")
	if userID == "" {
		http.Error(w, "userId query parameter required", http.StatusBadRequest)
		return
	}
	// Browsers resend Last-Event-ID automatically when an EventSource
	// reconnects, so a dropped stream resumes instead of silently skipping
	// whatever arrived while it was down.
	lastID := r.URL.Query().Get("lastEventId")
	if lastID == "" {
		lastID = r.Header.Get("Last-Event-ID")
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	// The server's ReadTimeout would otherwise cancel the request context
	// after 10s, closing the stream and forcing a reconnect (which used to
	// drop notifications published during the gap).
	if err := http.NewResponseController(w).SetWriteDeadline(time.Time{}); err != nil {
		http.Error(w, "could not disable streaming write timeout", http.StatusInternalServerError)
		return
	}
	if err := http.NewResponseController(w).SetReadDeadline(time.Time{}); err != nil {
		http.Error(w, "could not disable streaming read timeout", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	writer, ok := w.(io.Writer)
	if !ok {
		return
	}

	if _, err := fmt.Fprint(writer, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()

	streamStart := "$"
	if lastID != "" {
		streamStart = lastID
	}

	for {
		select {
		case <-r.Context().Done():
			return
		default:
		}

		args := &redis.XReadArgs{
			Streams: []string{notificationservice.RedisNotificationStream, streamStart},
			Count:   20,
			Block:   redisBlockMillis,
		}
		streams, err := redisClient.XRead(r.Context(), args).Result()
		if err != nil {
			// A blocked read that times out at the socket level is expected
			// occasionally; treat it like an empty poll instead of tearing
			// down the stream (which used to drop notifications).
			if err == redis.Nil || isTimeout(err) {
				continue
			}
			return
		}

		for _, stream := range streams {
			for _, m := range stream.Messages {
				streamStart = m.ID

				recipientID, _ := m.Values["recipient_id"].(string)
				if recipientID != userID {
					continue
				}
				payload, _ := m.Values["payload"].(string)
				if payload == "" {
					continue
				}
				fmt.Fprintf(writer, "id: %s\ndata: %s\n\n", m.ID, payload)
				flusher.Flush()
			}
		}
	}
}
