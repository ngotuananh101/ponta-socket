// Package metrics serves the Metrics history page: live counters plus
// the downsampled historical series from metric_samples. Read-only for
// admins and viewers alike. (The Prometheus endpoint stays at
// /metrics; this page lives at /metrics/history to avoid colliding.)
package metrics

import (
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
)

func Index(r *web.Request) *web.Response {
	rng := services.ParseHistoryRange(r.URL.Query().Get("range"))
	svc := services.From(r)
	points, err := svc.MetricHistory(r, rng, time.Now().UTC())
	if err != nil {
		return web.Fail(err)
	}
	hub := svc.Hub
	in, out := hub.Totals()
	whOK, whFail := hub.WebhookTotals()
	return inertia.Render("Metrics/Index", inertia.Props{
		"range":  rng.Key,
		"points": points,
		"current": map[string]any{
			"connections":     hub.ConnectionCount(),
			"channels":        len(hub.Channels("", "")),
			"messages_in":     in,
			"messages_out":    out,
			"webhook_success": whOK,
			"webhook_failed":  whFail,
			"uptime_sec":      int(hub.Uptime().Seconds()),
		},
		"sampleIntervalSec": int(svc.MetricsInterval.Seconds()),
		"retentionDays":     int(svc.MetricsRetention.Hours() / 24),
	})
}
