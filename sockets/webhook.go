package sockets

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Webhook event names, matching Pusher's webhook types.
const (
	WebhookChannelOccupied = "channel_occupied"
	WebhookChannelVacated  = "channel_vacated"
	WebhookMemberAdded     = "member_added"
	WebhookMemberRemoved   = "member_removed"
	WebhookClientEvent     = "client_event"
	WebhookCacheMiss       = "cache_miss"
)

// WebhookEventNames lists every webhook type an app can enable.
var WebhookEventNames = []string{
	WebhookChannelOccupied,
	WebhookChannelVacated,
	WebhookMemberAdded,
	WebhookMemberRemoved,
	WebhookClientEvent,
	WebhookCacheMiss,
}

// WebhookEvent is one event inside a webhook payload's "events" array.
type WebhookEvent struct {
	Name     string          `json:"name"`
	Channel  string          `json:"channel"`
	Event    string          `json:"event,omitempty"` // client_event only
	Data     json.RawMessage `json:"data,omitempty"`  // client_event only, as sent by the client
	SocketID string          `json:"socket_id,omitempty"`
	UserID   string          `json:"user_id,omitempty"`
}

// WebhookDelivery is the outcome of one webhook POST (after retries),
// handed to the recorder for persistence.
type WebhookDelivery struct {
	AppID      string
	AppName    string
	URL        string
	Events     []WebhookEvent
	Payload    []byte
	Status     string // "success" | "failed"
	HTTPStatus int    // 0 when no response was received
	Attempts   int
	Error      string
	CreatedAt  time.Time
}

// WebhookRecorder persists deliveries. It is called from a background
// goroutine with a context that carries no application values; the
// implementation supplies its own (see services).
type WebhookRecorder interface {
	RecordWebhook(ctx context.Context, d WebhookDelivery) error
}

func (a App) webhookEnabled(name string) bool {
	for _, e := range a.WebhookEvents {
		if e == name {
			return true
		}
	}
	return false
}

// ValidateWebhookURL reports whether raw is an http(s) URL with a host.
// Private/loopback targets are allowed on purpose: this is self-hosted
// and webhooks to localhost/LAN services are a primary use case.
func ValidateWebhookURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// emitWebhook queues one webhook event for async delivery. It never
// blocks the socket/REST path. The app snapshot decides: an app whose
// last known state was enabled still gets channel_vacated when it is
// disabled or deleted (that is what emptied the channel), while a
// disabled app produces no other events because nothing can subscribe.
func (h *Hub) emitWebhook(app App, ev WebhookEvent) {
	if !app.Enabled || app.WebhookURL == "" || !app.webhookEnabled(ev.Name) {
		return
	}
	payload, err := json.Marshal(map[string]any{
		"time_ms": h.now().UnixMilli(),
		"events":  []WebhookEvent{ev},
	})
	if err != nil {
		return
	}
	job := webhookJob{app: app, payload: payload, events: []WebhookEvent{ev}}
	if h.enqueueWebhookStream(job) {
		return
	}
	h.webhookWG.Add(1)
	select {
	case h.webhookQueue <- job:
	default:
		// Queue full (receiver slower than event rate): deliver out
		// of band rather than block or drop.
		go func() {
			defer h.webhookWG.Done()
			h.deliverWebhook(job.app, job.payload, job.events)
		}()
	}
}

// WaitWebhooks blocks until in-flight webhook deliveries finish. It
// exists for tests and graceful shutdown; production code should not
// need it.
func (h *Hub) WaitWebhooks() {
	h.webhookWG.Wait()
	h.waitWebhookStream()
}

func (h *Hub) deliverWebhook(app App, payload []byte, events []WebhookEvent) {
	status, attempts, err := SendWebhook(context.Background(), h.webhookClient(), app,
		payload, h.cfg.WebhookMaxAttempts, h.cfg.WebhookRetryDelay)
	d := WebhookDelivery{
		AppID: app.ID, AppName: app.Name, URL: app.WebhookURL,
		Events: events, Payload: payload, HTTPStatus: status,
		Attempts: attempts, CreatedAt: h.now().UTC(),
	}
	if err == nil {
		d.Status = "success"
	} else {
		d.Status = "failed"
		d.Error = err.Error()
	}
	h.countWebhook(app.ID, d.Status == "success")
	if h.cfg.WebhookRecorder != nil {
		_ = h.cfg.WebhookRecorder.RecordWebhook(context.Background(), d)
	}
}

func (h *Hub) webhookClient() *http.Client {
	if h.cfg.WebhookHTTPClient != nil {
		return h.cfg.WebhookHTTPClient
	}
	timeout := h.cfg.WebhookTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &http.Client{Timeout: timeout}
}

// SendWebhook POSTs a signed webhook payload, retrying network errors,
// 429 and 5xx up to maxAttempts total attempts with doubling backoff
// starting at retryDelay. Other 4xx responses are not retried: the
// receiver understood and rejected the request. It returns the last
// HTTP status (0 if none), the attempts made, and nil on a 2xx.
func SendWebhook(ctx context.Context, client *http.Client, app App, payload []byte, maxAttempts int, retryDelay time.Duration) (int, int, error) {
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	if retryDelay < 0 {
		retryDelay = 0
	}
	mac := hmac.New(sha256.New, []byte(app.Secret))
	mac.Write(payload)
	signature := hex.EncodeToString(mac.Sum(nil))

	var lastStatus int
	var lastErr error
	delay := retryDelay
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if attempt > 1 && delay > 0 {
			select {
			case <-ctx.Done():
				return lastStatus, attempt - 1, ctx.Err()
			case <-time.After(delay):
			}
			delay *= 2
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, app.WebhookURL, bytes.NewReader(payload))
		if err != nil {
			return 0, attempt, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Pusher-Key", app.Key)
		req.Header.Set("X-Pusher-Signature", signature)
		req.Header.Set("User-Agent", "ponta-socket/0.2")

		resp, err := client.Do(req)
		if err != nil {
			lastStatus, lastErr = 0, err
			continue
		}
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		lastStatus = resp.StatusCode
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return lastStatus, attempt, nil
		}
		lastErr = fmt.Errorf("webhook endpoint returned HTTP %d", resp.StatusCode)
		if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
			return lastStatus, attempt, lastErr
		}
	}
	return lastStatus, maxAttempts, lastErr
}
