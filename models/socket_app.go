package models

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// SocketApp is one tenant application clients connect to, mirroring a
// Pusher "app" (app_id / key / secret). The secret is never serialized;
// it is only revealed once, via flash, when created or rotated.
type SocketApp struct {
	model.Model

	ID                       int64             `json:"id"`
	AppID                    string            `json:"app_id"`
	Key                      string            `json:"key"`
	Secret                   string            `json:"-"`
	Name                     string            `json:"name"`
	AllowedOrigins           db.JSON[[]string] `json:"allowed_origins"`
	Enabled                  bool              `json:"enabled"`
	MaxConnections           int64             `json:"max_connections"`
	MaxChannelsPerConnection int64             `json:"max_channels_per_connection"`
	MaxMessageSize           int64             `json:"max_message_size"`
	WebhookURL               string            `json:"webhook_url"`
	WebhookEvents            db.JSON[[]string] `json:"webhook_events"`
	CreatedAt                time.Time         `json:"created_at"`
	UpdatedAt                time.Time         `json:"updated_at"`
}

// RandomHex returns n random bytes hex-encoded.
func RandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// NewSocketApp builds an app with generated credentials.
func NewSocketApp(name string, origins []string) SocketApp {
	if origins == nil {
		origins = []string{}
	}
	return SocketApp{
		AppID:                    RandomHex(8),
		Key:                      RandomHex(16),
		Secret:                   RandomHex(32),
		Name:                     name,
		AllowedOrigins:           db.NewJSON(origins),
		Enabled:                  true,
		MaxChannelsPerConnection: 100,
		MaxMessageSize:           10240,
		WebhookEvents:            db.NewJSON([]string{}),
	}
}
