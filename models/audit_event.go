package models

import "time"

type AuditEvent struct {
	Action     string    `json:"action"`
	UserID     int       `json:"user_id"`
	OccurredAt time.Time `json:"occurred_at"`
}
