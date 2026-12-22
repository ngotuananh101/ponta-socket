package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// WebhookDelivery is one attempted webhook POST (after retries) for an
// app, kept for the dashboard. Payload is the exact signed body that
// was sent, so a failed delivery can be retried as-is. Retention is
// capped per app (see services); payloads are the app's own event
// data, never credentials.
type WebhookDelivery struct {
	model.Model

	ID          int64             `json:"id"`
	SocketAppID *int64            `json:"socket_app_id"`
	AppID       string            `json:"app_id"` // public app_id, kept after app deletion
	AppName     string            `json:"app_name"`
	URL         string            `json:"url"`
	Events      db.JSON[[]string] `json:"events"` // webhook event names in the payload
	Payload     string            `json:"payload"`
	Status      string            `json:"status"` // success | failed
	HTTPStatus  int64             `json:"http_status"`
	Attempts    int64             `json:"attempts"`
	Error       string            `json:"error"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}
