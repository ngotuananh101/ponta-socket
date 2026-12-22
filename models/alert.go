package models

import (
	"time"

	"go.laravel.com/model"
)

// Alert metrics evaluated by the sampler tick (see services/alerts.go).
// Gauges compare the latest sample; rates compare counter growth over
// the rule's evaluation window, per second (webhook_failures is a
// plain count over the window).
const (
	AlertMetricConnections     = "connections"
	AlertMetricChannels        = "channels"
	AlertMetricMessagesInRate  = "messages_in_rate"
	AlertMetricMessagesOutRate = "messages_out_rate"
	AlertMetricWebhookFailures = "webhook_failures"
)

// AlertMetricNames lists every metric a rule may watch, in UI order.
var AlertMetricNames = []string{
	AlertMetricConnections,
	AlertMetricChannels,
	AlertMetricMessagesInRate,
	AlertMetricMessagesOutRate,
	AlertMetricWebhookFailures,
}

// Alert operators.
const (
	AlertOpGT  = "gt"
	AlertOpGTE = "gte"
	AlertOpLT  = "lt"
	AlertOpLTE = "lte"
)

var AlertOperators = []string{AlertOpGT, AlertOpGTE, AlertOpLT, AlertOpLTE}

// Alert rule states. A rule fires once when its condition becomes
// true, stays firing (no repeat webhooks) until the condition clears
// (one resolved webhook), and cannot fire again until CooldownSeconds
// after the firing notification.
const (
	AlertStateOK     = "ok"
	AlertStateFiring = "firing"
)

// AlertRule is one threshold rule managed from the Alerts page.
// Secret, when set, signs webhook payloads (HMAC-SHA256 hex in the
// X-Ponta-Signature header); it is never serialized to the dashboard.
type AlertRule struct {
	model.Model

	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Metric          string     `json:"metric"`
	Operator        string     `json:"operator"`
	Threshold       float64    `json:"threshold"`
	WindowSeconds   int64      `json:"window_seconds"`
	CooldownSeconds int64      `json:"cooldown_seconds"`
	WebhookURL      string     `json:"webhook_url"`
	Secret          string     `json:"-"`
	Enabled         bool       `json:"enabled"`
	State           string     `json:"state"`
	LastValue       *float64   `json:"last_value"`
	LastFiredAt     *time.Time `json:"last_fired_at"`
	LastResolvedAt  *time.Time `json:"last_resolved_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// AlertEvent is one firing/resolved transition of a rule, with the
// webhook delivery outcome. RuleName/Metric are denormalized so the
// history stays readable after a rule is edited or deleted (the FK
// nulls on delete). Events are pruned with metric_samples retention.
type AlertEvent struct {
	model.Model

	ID          int64     `json:"id"`
	AlertRuleID *int64    `json:"alert_rule_id"`
	RuleName    string    `json:"rule_name"`
	Metric      string    `json:"metric"`
	Status      string    `json:"status"` // firing | resolved
	Value       float64   `json:"value"`
	Threshold   float64   `json:"threshold"`
	WebhookURL  string    `json:"webhook_url"`
	Delivery    string    `json:"delivery"` // success | failed
	HTTPStatus  int64     `json:"http_status"`
	Attempts    int64     `json:"attempts"`
	Error       string    `json:"error"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
