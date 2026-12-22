package models

import (
	"context"
	"time"

	"go.laravel.com/model"
)

// AuditLog records administrative actions taken in the dashboard.
type AuditLog struct {
	model.Model

	ID        int64     `json:"id"`
	UserID    *int64    `json:"user_id"`
	Action    string    `json:"action"`
	Subject   string    `json:"subject"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RecordAudit writes an audit entry; failures are ignored so auditing
// never blocks the action itself.
func RecordAudit(ctx context.Context, action, subject string) {
	entry := AuditLog{Action: action, Subject: subject}
	if user := CurrentUser(ctx); user != nil {
		entry.UserID = &user.ID
	}
	_ = model.Create(ctx, &entry)
}
