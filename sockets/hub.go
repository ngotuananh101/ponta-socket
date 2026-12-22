// Package sockets implements a Pusher Protocol v7 compatible WebSocket
// hub and its signed REST API, running inside the Laravel Go web process
// (mounted on Bare routes) so the dashboard shares live state with it.
//
// This exists instead of Laravel Go's built-in Reverb because the docs
// scope `reverb:start` to local development: a separate process with
// statically configured apps, which a dashboard cannot inspect, kick
// sockets from, or CRUD apps in dynamically.
package sockets

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// App is the hub's view of one tenant application.
type App struct {
	ID                       string // public app_id
	Key                      string
	Secret                   string
	Name                     string
	AllowedOrigins           []string
	Enabled                  bool
	MaxConnections           int64 // 0 = unlimited
	MaxChannelsPerConnection int64
	MaxMessageSize           int64 // bytes, 0 = default
	WebhookURL               string
	WebhookEvents            []string // enabled webhook types, see WebhookEventNames
}

// Lookup resolves apps from storage. It is called on connect, on every
// subscribe/signin (so secret rotation and disabling take effect live),
// and on every REST request. Implementations should be fast; a short
// cache is fine.
type Lookup interface {
	ByKey(ctx context.Context, key string) (App, bool)
	ByID(ctx context.Context, id string) (App, bool)
}

// Config controls the hub.
type Config struct {
	ActivityTimeout int // seconds advertised to clients (default 120)
	EventBufferSize int // recent events kept for the debug console (default 200)

	CacheTTL           time.Duration // cache-channel TTL (default 30m)
	WebhookTimeout     time.Duration // per-attempt webhook timeout (default 5s)
	WebhookMaxAttempts int           // total webhook attempts (default 3)
	WebhookRetryDelay  time.Duration // first retry backoff, doubling (default 500ms)
	WebhookHTTPClient  *http.Client  // optional; overrides WebhookTimeout
	WebhookRecorder    WebhookRecorder
	Now                func() time.Time // clock override for tests

	// RedisURL enables multi-node scaling when non-empty
	// (redis://host:6379/0). Empty keeps single-node behaviour.
	RedisURL string
	// NodeID identifies this instance in Redis; generated when empty.
	NodeID string
}

// EventRecord is one entry in the in-memory debug event ring buffer.
// Payloads are previews only and never persisted.
type EventRecord struct {
	Time    time.Time `json:"time"`
	AppID   string    `json:"app_id"`
	Channel string    `json:"channel"`
	Event   string    `json:"event"`
	Source  string    `json:"source"` // rest | client | dashboard | system
	Data    string    `json:"data"`
}

type appCounters struct {
	messagesIn     int64
	messagesOut    int64
	webhookSuccess int64
	webhookFailed  int64
}

// Hub holds all live socket state. Safe for concurrent use.
type Hub struct {
	cfg     Config
	lookup  Lookup
	started time.Time

	mu       sync.RWMutex
	conns    map[string]*connection
	channels map[string]map[string]map[string]*connection // appID -> channel -> socketID -> conn
	counters map[string]*appCounters
	events   []EventRecord
	cache    map[string]map[string]cachedEvent // appID -> channel -> last REST event

	webhookWG    sync.WaitGroup
	webhookQueue chan webhookJob

	cluster *cluster // nil in single-node mode
}

type webhookJob struct {
	app     App
	payload []byte
	events  []WebhookEvent
}

func New(cfg Config, lookup Lookup) *Hub {
	if cfg.ActivityTimeout <= 0 {
		cfg.ActivityTimeout = 120
	}
	if cfg.EventBufferSize <= 0 {
		cfg.EventBufferSize = 200
	}
	if cfg.WebhookMaxAttempts <= 0 {
		cfg.WebhookMaxAttempts = 3
	}
	if cfg.WebhookRetryDelay <= 0 {
		cfg.WebhookRetryDelay = 500 * time.Millisecond
	}
	h := &Hub{
		cfg:          cfg,
		lookup:       lookup,
		started:      time.Now(),
		conns:        make(map[string]*connection),
		channels:     make(map[string]map[string]map[string]*connection),
		counters:     make(map[string]*appCounters),
		cache:        make(map[string]map[string]cachedEvent),
		webhookQueue: make(chan webhookJob, 256),
	}
	// One delivery worker keeps webhook order (occupied before
	// member_added before cache_miss) without blocking socket paths.
	go func() {
		for job := range h.webhookQueue {
			h.deliverWebhook(job.app, job.payload, job.events)
			h.webhookWG.Done()
		}
	}()
	if cfg.RedisURL != "" {
		h.startCluster()
	}
	return h
}

func (h *Hub) now() time.Time {
	if h.cfg.Now != nil {
		return h.cfg.Now()
	}
	return time.Now()
}

// WebSocketHandler serves /app/{app_key}.
func (h *Hub) WebSocketHandler() http.Handler {
	return http.HandlerFunc(h.handleWebSocket)
}

// RESTHandler serves /apps/{app_id}/...
func (h *Hub) RESTHandler() http.Handler {
	return http.HandlerFunc(h.handleREST)
}

// MetricsHandler serves Prometheus-style metrics.
func (h *Hub) MetricsHandler() http.Handler {
	return http.HandlerFunc(h.handleMetrics)
}

func (h *Hub) Uptime() time.Duration { return time.Since(h.started) }

func (h *Hub) handleMetrics(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	b.WriteString("# HELP socket_connections Current WebSocket connections\n# TYPE socket_connections gauge\n")
	b.WriteString("# HELP socket_messages_in_total Messages received from clients\n# TYPE socket_messages_in_total counter\n")
	b.WriteString("# HELP socket_messages_out_total Messages delivered to clients\n# TYPE socket_messages_out_total counter\n")
	b.WriteString("# HELP socket_webhook_deliveries_total Webhook deliveries by final status\n# TYPE socket_webhook_deliveries_total counter\n")
	fmt.Fprintf(&b, "socket_connections %d\n", h.ConnectionCount())
	for appID := range h.countersSnapshot() {
		in, out := h.Counters(appID)
		fmt.Fprintf(&b, "socket_messages_in_total{app_id=%q} %d\n", appID, in)
		fmt.Fprintf(&b, "socket_messages_out_total{app_id=%q} %d\n", appID, out)
		success, failed := h.WebhookCounters(appID)
		fmt.Fprintf(&b, "socket_webhook_deliveries_total{app_id=%q,status=\"success\"} %d\n", appID, success)
		fmt.Fprintf(&b, "socket_webhook_deliveries_total{app_id=%q,status=\"failed\"} %d\n", appID, failed)
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	w.Write([]byte(b.String()))
}

func (h *Hub) countersSnapshot() map[string]bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[string]bool, len(h.counters))
	for id := range h.counters {
		out[id] = true
	}
	return out
}

func (h *Hub) ConnectionCount() int {
	if entries, ok := h.registryEntries(); ok {
		return len(entries)
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.conns)
}

func (h *Hub) AppConnectionCount(appID string) int {
	if entries, ok := h.registryEntries(); ok {
		n := 0
		for _, e := range entries {
			if e.Info.AppID == appID {
				n++
			}
		}
		return n
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	n := 0
	for _, c := range h.conns {
		if c.appID == appID {
			n++
		}
	}
	return n
}

func (h *Hub) Counters(appID string) (in, out int64) {
	h.mu.RLock()
	if c, ok := h.counters[appID]; ok {
		in, out = c.messagesIn, c.messagesOut
	}
	h.mu.RUnlock()
	if remote, ok := h.remoteCounters()[appID]; ok {
		in += remote.In
		out += remote.Out
	}
	return in, out
}

// Totals returns summed message counters across apps.
func (h *Hub) Totals() (in, out int64) {
	h.mu.RLock()
	for _, c := range h.counters {
		in += c.messagesIn
		out += c.messagesOut
	}
	h.mu.RUnlock()
	for _, remote := range h.remoteCounters() {
		in += remote.In
		out += remote.Out
	}
	return in, out
}

func (h *Hub) countIn(appID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.counterLocked(appID).messagesIn++
}

// WebhookCounters returns final webhook delivery counts for an app.
func (h *Hub) WebhookCounters(appID string) (success, failed int64) {
	h.mu.RLock()
	if c, ok := h.counters[appID]; ok {
		success, failed = c.webhookSuccess, c.webhookFailed
	}
	h.mu.RUnlock()
	if remote, ok := h.remoteCounters()[appID]; ok {
		success += remote.WhOK
		failed += remote.WhFail
	}
	return success, failed
}

// WebhookTotals returns summed final webhook delivery counts across
// apps and, when Redis scaling is on, across nodes.
func (h *Hub) WebhookTotals() (success, failed int64) {
	h.mu.RLock()
	for _, c := range h.counters {
		success += c.webhookSuccess
		failed += c.webhookFailed
	}
	h.mu.RUnlock()
	for _, remote := range h.remoteCounters() {
		success += remote.WhOK
		failed += remote.WhFail
	}
	return success, failed
}

// RecordWebhookResult counts a delivery finished outside the hub
// (manual retry from the dashboard) in the same metrics.
func (h *Hub) RecordWebhookResult(appID string, success bool) {
	h.countWebhook(appID, success)
}

func (h *Hub) countWebhook(appID string, success bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if success {
		h.counterLocked(appID).webhookSuccess++
	} else {
		h.counterLocked(appID).webhookFailed++
	}
}

func (h *Hub) countOut(appID string, n int) {
	if n == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.counterLocked(appID).messagesOut += int64(n)
}

func (h *Hub) counterLocked(appID string) *appCounters {
	c, ok := h.counters[appID]
	if !ok {
		c = &appCounters{}
		h.counters[appID] = c
	}
	return c
}

func (h *Hub) recordEvent(appID, channel, event, source string, data []byte) {
	preview := string(data)
	if len(preview) > 512 {
		preview = preview[:512] + "…"
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, EventRecord{
		Time: time.Now().UTC(), AppID: appID, Channel: channel,
		Event: event, Source: source, Data: preview,
	})
	if len(h.events) > h.cfg.EventBufferSize {
		h.events = append([]EventRecord(nil), h.events[len(h.events)-h.cfg.EventBufferSize:]...)
	}
}

// RecentEvents returns newest-first events, optionally filtered by app.
func (h *Hub) RecentEvents(appID string, limit int) []EventRecord {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]EventRecord, 0, len(h.events))
	for i := len(h.events) - 1; i >= 0; i-- {
		if appID != "" && h.events[i].AppID != appID {
			continue
		}
		out = append(out, h.events[i])
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// ChannelInfo describes one occupied channel.
type ChannelInfo struct {
	AppID             string   `json:"app_id"`
	Name              string   `json:"name"`
	Type              string   `json:"type"`
	SubscriptionCount int      `json:"subscription_count"`
	UserCount         int      `json:"user_count,omitempty"`
	Users             []string `json:"users,omitempty"`
}

func channelType(name string) string {
	switch {
	case strings.HasPrefix(name, "presence-cache-"):
		return "presence-cache"
	case strings.HasPrefix(name, "private-cache-"):
		return "private-cache"
	case strings.HasPrefix(name, "cache-"):
		return "cache"
	case isPresenceChannel(name):
		return "presence"
	case isPrivateChannel(name):
		return "private"
	default:
		return "public"
	}
}

// Channels lists occupied channels, optionally for one app / name prefix.
func (h *Hub) Channels(appID, prefix string) []ChannelInfo {
	if channels, ok := h.globalChannels(appID, prefix); ok {
		return channels
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := []ChannelInfo{}
	for aid, chans := range h.channels {
		if appID != "" && aid != appID {
			continue
		}
		for name, subs := range chans {
			if prefix != "" && !strings.HasPrefix(name, prefix) {
				continue
			}
			info := ChannelInfo{AppID: aid, Name: name, Type: channelType(name), SubscriptionCount: len(subs)}
			if isPresenceChannel(name) {
				users := map[string]bool{}
				for _, c := range subs {
					if sub := c.subscription(name); sub != nil && sub.userID != "" {
						users[sub.userID] = true
					}
				}
				for u := range users {
					info.Users = append(info.Users, u)
				}
				sort.Strings(info.Users)
				info.UserCount = len(info.Users)
			}
			out = append(out, info)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AppID != out[j].AppID {
			return out[i].AppID < out[j].AppID
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Publish delivers an event to a channel's subscribers and returns the
// number of deliveries. excludeSocket skips one connection.
func (h *Hub) Publish(appID, channel, event string, data json.RawMessage, excludeSocket, source string) int {
	// Only server-triggered (REST) events populate cache channels;
	// client events and dashboard publishes must not overwrite them.
	if source == "rest" && isCacheChannel(channel) {
		h.storeCache(appID, channel, event, data)
	}
	delivered := h.publishLocal(appID, channel, event, data, excludeSocket, source)
	h.publishBus(busMessage{
		Kind: "event", AppID: appID, Channel: channel, Event: event,
		Data: data, Exclude: excludeSocket, Source: source,
		Ts: time.Now().UnixMilli(),
	})
	return delivered
}

// publishLocal delivers to this node's subscribers only.
func (h *Hub) publishLocal(appID, channel, event string, data json.RawMessage, excludeSocket, source string) int {
	return h.publishLocalAt(appID, channel, event, data, excludeSocket, source, 0)
}

func (h *Hub) publishLocalAt(appID, channel, event string, data json.RawMessage, excludeSocket, source string, eventTs int64) int {
	msg, err := marshalMessage(event, channel, data)
	if err != nil {
		return 0
	}
	h.mu.RLock()
	var targets []*connection
	if chans, ok := h.channels[appID]; ok {
		for sid, c := range chans[channel] {
			if sid == excludeSocket {
				continue
			}
			if eventTs > 0 && (event == "pusher_internal:member_added" || event == "pusher_internal:member_removed") {
				if sub := c.subscription(channel); sub != nil && sub.createdAt.UnixMilli() > eventTs {
					continue
				}
			}
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()

	delivered := 0
	for _, c := range targets {
		if c.enqueue(msg) {
			delivered++
		}
	}
	h.countOut(appID, delivered)
	h.recordEvent(appID, channel, event, source, data)
	return delivered
}

// TerminateUser closes every connection signed in as userID for an
// app, on every node when Redis scaling is on.
func (h *Hub) TerminateUser(appID, userID string) int {
	if entries, ok := h.registryEntries(); ok {
		n := 0
		for _, e := range entries {
			if e.Info.AppID == appID && e.Info.UserID == userID {
				n++
			}
		}
		h.terminateUserLocal(appID, userID)
		h.publishBus(busMessage{Kind: "terminate_user", AppID: appID, UserID: userID})
		return n
	}
	return h.terminateUserLocal(appID, userID)
}

func (h *Hub) terminateUserLocal(appID, userID string) int {
	h.mu.RLock()
	var targets []*connection
	for _, c := range h.conns {
		if c.appID == appID && c.effectiveUserID() == userID {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range targets {
		c.closeWithError(4009, "Connection terminated by server")
	}
	return len(targets)
}

// DisconnectSocket closes one connection by socket id, wherever it
// is connected when Redis scaling is on.
func (h *Hub) DisconnectSocket(socketID string) bool {
	if h.disconnectSocketLocal(socketID) {
		return true
	}
	if entries, ok := h.registryEntries(); ok {
		for _, e := range entries {
			if e.Info.SocketID == socketID {
				h.publishBus(busMessage{Kind: "disconnect_socket", Socket: socketID})
				return true
			}
		}
	}
	return false
}

func (h *Hub) disconnectSocketLocal(socketID string) bool {
	h.mu.RLock()
	c, ok := h.conns[socketID]
	h.mu.RUnlock()
	if !ok {
		return false
	}
	c.closeWithError(4009, "Connection terminated by administrator")
	return true
}

// DisconnectApp closes every connection of an app (disable/delete)
// and drops its cached channel events.
func (h *Hub) DisconnectApp(appID string) int {
	h.clearAppCache(appID)
	n := h.disconnectAppLocal(appID)
	h.publishBus(busMessage{Kind: "disconnect_app", AppID: appID})
	return n
}

func (h *Hub) disconnectAppLocal(appID string) int {
	h.mu.RLock()
	var targets []*connection
	for _, c := range h.conns {
		if c.appID == appID {
			targets = append(targets, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range targets {
		c.closeWithError(4009, "Application disabled")
	}
	return len(targets)
}

func marshalMessage(event, channel string, data json.RawMessage) ([]byte, error) {
	frame := map[string]any{"event": event}
	if channel != "" {
		frame["channel"] = channel
	}
	if len(data) > 0 {
		frame["data"] = data
	}
	return json.Marshal(frame)
}

// dataString wraps a value as the protocol's stringified-JSON data field.
func dataString(v any) json.RawMessage {
	inner, _ := json.Marshal(v)
	outer, _ := json.Marshal(string(inner))
	return outer
}

// NormalizeData passes Pusher's string data through; raw objects are
// stringified so clients see the same shape as from Pusher Cloud.
func NormalizeData(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`"{}"`)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return raw
	}
	encoded, _ := json.Marshal(string(raw))
	return encoded
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
