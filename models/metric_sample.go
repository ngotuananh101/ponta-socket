package models

import (
	"time"

	"go.laravel.com/model"
)

// MetricSample is one periodic snapshot of whole-server socket state,
// written by the metrics sampler (see services/metrics.go). Connections,
// Channels and Apps are gauges at SampledAt. MessagesIn/Out and
// WebhookSuccess/Failed are cumulative counters summed across nodes;
// because a node restart resets its counters, a later sample can be
// lower than an earlier one — rate calculations must treat a decrease
// as a reset (count only the post-reset value), never as negative
// traffic. Rows older than the retention window are pruned by the
// sampler.
type MetricSample struct {
	model.Model

	ID             int64     `json:"id"`
	SampledAt      time.Time `json:"sampled_at"`
	Connections    int64     `json:"connections"`
	Channels       int64     `json:"channels"`
	Apps           int64     `json:"apps"`
	MessagesIn     int64     `json:"messages_in"`
	MessagesOut    int64     `json:"messages_out"`
	WebhookSuccess int64     `json:"webhook_success"`
	WebhookFailed  int64     `json:"webhook_failed"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
