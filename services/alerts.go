package services

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// Alert evaluation runs inside the metrics sampler tick, under the
// same cluster lock, so with Redis scaling exactly one node evaluates
// (and sends webhooks) per tick. Semantics:
//
//   - connections / channels: gauge from the latest sample; the
//     condition must hold for every sample in the rule's window
//     (window 0 = latest sample only; not enough history yet = not
//     breaching, so a fresh deploy cannot fire a "for 5m" rule early).
//   - messages_in_rate / messages_out_rate: counter growth over the
//     window, per second (reset aware; needs a baseline sample at or
//     before the window start, else the value is 0).
//   - webhook_failures: failed-delivery count over the window.
//
// A rule fires once when its condition becomes true and sends one
// "firing" webhook; while it stays true nothing more is sent. When
// the condition clears it sends one "resolved" webhook. After a
// firing notification the rule cannot fire again until its cooldown
// has elapsed (a breach inside the cooldown is suppressed; if it is
// still breaching when the cooldown ends, it fires then). Disabling
// or deleting a firing rule sends no resolved webhook. Every
// transition is stored in alert_events with its delivery outcome.
//
// Webhook payload (POST, application/json):
//
//	{"rule_id":1,"rule":"High connections","metric":"connections",
//	 "operator":"gt","threshold":100,"value":132,"status":"firing",
//	 "window_seconds":300,"time":"2026-12-22T16:30:00Z"}
//
// When the rule has a secret, the raw body is signed with
// HMAC-SHA256 (hex) in X-Ponta-Signature; without a secret the
// payload is unsigned. Delivery: 5s timeout, up to 2 attempts on
// network errors / 429 / 5xx. Private/loopback URLs are allowed, as
// with app webhooks — only admins can create rules.

// alertPayload is the JSON body sent to a rule's webhook URL.
type alertPayload struct {
	RuleID        int64   `json:"rule_id"`
	Rule          string  `json:"rule"`
	Metric        string  `json:"metric"`
	Operator      string  `json:"operator"`
	Threshold     float64 `json:"threshold"`
	Value         float64 `json:"value"`
	Status        string  `json:"status"` // firing | resolved
	WindowSeconds int64   `json:"window_seconds"`
	Time          string  `json:"time"`
}

// evaluateAlerts checks every enabled rule against stored samples.
// Failures are logged per rule and never abort the tick.
func (s *Services) evaluateAlerts(ctx context.Context, now time.Time) {
	rules, err := model.Query[models.AlertRule]().
		WhereEq("enabled", true).OrderBy("id").Get(ctx)
	if err != nil {
		log.Printf("alerts: loading rules failed: %v", err)
		return
	}
	if len(rules) == 0 {
		return
	}
	maxWindow := int64(0)
	for _, rule := range rules {
		if rule.WindowSeconds > maxWindow {
			maxWindow = rule.WindowSeconds
		}
	}
	// One lookback covering the widest window plus a baseline sample
	// before it for rate metrics.
	from := now.Add(-time.Duration(maxWindow)*time.Second - 2*s.MetricsInterval - time.Minute)
	samples, err := model.Query[models.MetricSample]().
		WhereGe("sampled_at", from).
		OrderBy("sampled_at").OrderBy("id").
		Get(ctx)
	if err != nil {
		log.Printf("alerts: loading samples failed: %v", err)
		return
	}
	if len(samples) == 0 {
		return
	}
	for i := range rules {
		s.evaluateRule(ctx, &rules[i], samples, now)
	}
}

func (s *Services) evaluateRule(ctx context.Context, rule *models.AlertRule, samples []models.MetricSample, now time.Time) {
	value, breaching := alertValue(rule, samples, now)

	values := db.Values{"last_value": value}
	switch {
	case breaching && rule.State != models.AlertStateFiring:
		if rule.LastFiredAt != nil &&
			now.Sub(*rule.LastFiredAt) < time.Duration(rule.CooldownSeconds)*time.Second {
			// Inside cooldown: stay ok, re-check next tick.
			break
		}
		values["state"] = models.AlertStateFiring
		values["last_fired_at"] = now
		if err := model.Update(ctx, rule, values); err != nil {
			log.Printf("alerts: rule %d state update failed: %v", rule.ID, err)
			return
		}
		s.notifyAlert(ctx, rule, models.AlertStateFiring, value, now)
		return
	case !breaching && rule.State == models.AlertStateFiring:
		values["state"] = models.AlertStateOK
		values["last_resolved_at"] = now
		if err := model.Update(ctx, rule, values); err != nil {
			log.Printf("alerts: rule %d state update failed: %v", rule.ID, err)
			return
		}
		s.notifyAlert(ctx, rule, "resolved", value, now)
		return
	}
	if err := model.Update(ctx, rule, values); err != nil {
		log.Printf("alerts: rule %d last_value update failed: %v", rule.ID, err)
	}
}

// alertValue computes the rule's current metric value and whether the
// condition breaches. samples are oldest-first and include the fresh
// sample from this tick.
func alertValue(rule *models.AlertRule, samples []models.MetricSample, now time.Time) (float64, bool) {
	latest := samples[len(samples)-1]
	window := time.Duration(rule.WindowSeconds) * time.Second
	windowStart := now.Add(-window)

	switch rule.Metric {
	case models.AlertMetricConnections, models.AlertMetricChannels:
		gauge := func(sample models.MetricSample) float64 {
			if rule.Metric == models.AlertMetricConnections {
				return float64(sample.Connections)
			}
			return float64(sample.Channels)
		}
		value := gauge(latest)
		if window <= 0 {
			return value, compareAlert(value, rule.Operator, rule.Threshold)
		}
		// Sustained breach: history must cover the window start and
		// every sample inside the window must breach.
		if samples[0].SampledAt.After(windowStart) {
			return value, false
		}
		for _, sample := range samples {
			if sample.SampledAt.Before(windowStart) {
				continue
			}
			if !compareAlert(gauge(sample), rule.Operator, rule.Threshold) {
				return value, false
			}
		}
		return value, true

	case models.AlertMetricMessagesInRate, models.AlertMetricMessagesOutRate, models.AlertMetricWebhookFailures:
		counter := func(sample models.MetricSample) int64 {
			switch rule.Metric {
			case models.AlertMetricMessagesInRate:
				return sample.MessagesIn
			case models.AlertMetricMessagesOutRate:
				return sample.MessagesOut
			default:
				return sample.WebhookFailed
			}
		}
		// Baseline: last sample at or before the window start; fall
		// back to the earliest sample when history is shorter (the
		// rate then covers the available span).
		baseline := samples[0]
		for _, sample := range samples {
			if sample.SampledAt.After(windowStart) {
				break
			}
			baseline = sample
		}
		elapsed := latest.SampledAt.Sub(baseline.SampledAt).Seconds()
		if elapsed <= 0 {
			return 0, compareAlert(0, rule.Operator, rule.Threshold)
		}
		delta := counter(latest) - counter(baseline)
		if delta < 0 {
			delta = counter(latest) // counter reset (node restart)
		}
		if delta < 0 {
			delta = 0
		}
		value := float64(delta)
		if rule.Metric != models.AlertMetricWebhookFailures {
			value = value / elapsed
		}
		return value, compareAlert(value, rule.Operator, rule.Threshold)
	}
	return 0, false
}

func compareAlert(value float64, operator string, threshold float64) bool {
	switch operator {
	case models.AlertOpGT:
		return value > threshold
	case models.AlertOpGTE:
		return value >= threshold
	case models.AlertOpLT:
		return value < threshold
	case models.AlertOpLTE:
		return value <= threshold
	}
	return false
}

// notifyAlert sends the transition webhook and records the event with
// its delivery outcome. The state change is already persisted, so a
// failed delivery never re-fires on the next tick.
func (s *Services) notifyAlert(ctx context.Context, rule *models.AlertRule, status string, value float64, now time.Time) {
	payload, err := json.Marshal(alertPayload{
		RuleID:        rule.ID,
		Rule:          rule.Name,
		Metric:        rule.Metric,
		Operator:      rule.Operator,
		Threshold:     rule.Threshold,
		Value:         value,
		Status:        status,
		WindowSeconds: rule.WindowSeconds,
		Time:          now.UTC().Format(time.RFC3339),
	})
	if err != nil {
		log.Printf("alerts: rule %d payload encode failed: %v", rule.ID, err)
		return
	}
	httpStatus, attempts, sendErr := s.sendAlertWebhook(ctx, rule, payload)

	event := models.AlertEvent{
		AlertRuleID: &rule.ID,
		RuleName:    rule.Name,
		Metric:      rule.Metric,
		Status:      status,
		Value:       value,
		Threshold:   rule.Threshold,
		WebhookURL:  rule.WebhookURL,
		Delivery:    "success",
		HTTPStatus:  int64(httpStatus),
		Attempts:    int64(attempts),
	}
	if sendErr != nil {
		event.Delivery = "failed"
		event.Error = sendErr.Error()
		log.Printf("alerts: rule %d (%s) %s webhook failed: %v", rule.ID, rule.Name, status, sendErr)
	}
	if err := model.Create(ctx, &event); err != nil {
		log.Printf("alerts: rule %d event record failed: %v", rule.ID, err)
	}
}

// sendAlertWebhook POSTs the payload with up to 2 attempts (network
// errors, 429 and 5xx retry once after 500ms; other 4xx do not).
func (s *Services) sendAlertWebhook(ctx context.Context, rule *models.AlertRule, payload []byte) (int, int, error) {
	client := s.AlertHTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	var lastErr error
	status := 0
	for attempt := 1; attempt <= 2; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return status, attempt - 1, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, rule.WebhookURL, bytes.NewReader(payload))
		if err != nil {
			cancel()
			return 0, attempt, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "ponta-socket/0.2")
		req.Header.Set("X-Ponta-Alert-Rule", fmt.Sprintf("%d", rule.ID))
		if rule.Secret != "" {
			mac := hmac.New(sha256.New, []byte(rule.Secret))
			mac.Write(payload)
			req.Header.Set("X-Ponta-Signature", hex.EncodeToString(mac.Sum(nil)))
		}
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		cancel()
		status = resp.StatusCode
		if status >= 200 && status < 300 {
			return status, attempt, nil
		}
		lastErr = fmt.Errorf("webhook returned HTTP %d", status)
		if status != http.StatusTooManyRequests && status < 500 {
			return status, attempt, lastErr
		}
	}
	return status, 2, lastErr
}
