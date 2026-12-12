// Package db holds the data model for the user activity audit trail.
package db

import (
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// BunUserActivityLog is an immutable record of one GraphQL mutation
// execution: who did it, which branch/app, from where, request + response
// payloads, and how long it took.
type BunUserActivityLog struct {
	bun.BaseModel `bun:"table:user_activity_logs"`

	ID           string    `bun:"id,pk,type:uuid,default:gen_random_uuid()" json:"id"`
	UserID       *string   `bun:"user_id"                      json:"userId"`
	BranchID     *string   `bun:"branch_id"                    json:"branchId"`
	AppID        *string   `bun:"app_id"                       json:"appId"`
	IP           string    `bun:"ip,notnull"                   json:"ip"`
	OpName       string    `bun:"op_name,notnull"              json:"opName"`
	Method       string    `bun:"method,notnull,default:'POST /graphql'" json:"method"`
	RequestBody  *string   `bun:"request_body"                 json:"requestBody"`
	ResponseBody *string   `bun:"response_body"                json:"responseBody"`
	DurationMs   int64     `bun:"duration_ms,notnull"          json:"durationMs"`
	CreatedAt    time.Time `bun:"created_at,notnull,default:now()" json:"createdAt"`
	Status       int       `bun:"status,notnull"               json:"status"`
}

// NewActivityLog builds a new row ready for insertion. Payloads are capped
// at MaxPayloadLen to prevent unbounded storage growth.
const MaxPayloadLen = 128_000 // 128 KB

func NewActivityLog(userID, branchID, appID, ip, opName, method string, requestBody, responseBody []byte, durationMs int64, status int) *BunUserActivityLog {
	return &BunUserActivityLog{
		ID:           uuid.NewString(),
		UserID:       ptr(userID),
		BranchID:     ptr(branchID),
		AppID:        ptr(appID),
		IP:           ip,
		OpName:       opName,
		Method:       method,
		RequestBody:  capPayload(requestBody),
		ResponseBody: capPayload(responseBody),
		DurationMs:   durationMs,
		CreatedAt:    time.Now(),
		Status:       status,
	}
}

func ptr(s string) *string { return &s }

// capPayload truncates a byte slice to MaxPayloadLen bytes, returning nil
// if the input exceeds that limit (so we don't store garbage).
func capPayload(b []byte) *string {
	if len(b) > MaxPayloadLen {
		// Truncate but add a marker so the consumer knows it was cut.
		b = append(b[:MaxPayloadLen-8], "...(truncated)"...)
	}
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	return &s
}
