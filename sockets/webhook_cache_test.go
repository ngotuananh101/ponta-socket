package sockets_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"app/sockets"
)

// --- helpers ---------------------------------------------------------------

func newServerWith(t *testing.T, app sockets.App, cfg sockets.Config) (*sockets.Hub, *httptest.Server) {
	t.Helper()
	hub := sockets.New(cfg, fakeLookup{app: app})
	mux := http.NewServeMux()
	mux.Handle("/app/", hub.WebSocketHandler())
	mux.Handle("/apps/", hub.RESTHandler())
	mux.Handle("/metrics", hub.MetricsHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return hub, srv
}

type webhookRequest struct {
	header http.Header
	body   []byte
	events []sockets.WebhookEvent
}

type webhookReceiver struct {
	mu       sync.Mutex
	requests []webhookRequest
	statuses []int // consumed in order; last repeats
}

func newReceiver(t *testing.T, statuses ...int) (*webhookReceiver, *httptest.Server) {
	t.Helper()
	r := &webhookReceiver{statuses: statuses}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		var payload struct {
			TimeMs int64                  `json:"time_ms"`
			Events []sockets.WebhookEvent `json:"events"`
		}
		_ = json.Unmarshal(body, &payload)
		r.mu.Lock()
		r.requests = append(r.requests, webhookRequest{header: req.Header.Clone(), body: body, events: payload.Events})
		status := http.StatusOK
		if len(r.statuses) > 0 {
			status = r.statuses[0]
			if len(r.statuses) > 1 {
				r.statuses = r.statuses[1:]
			}
		}
		r.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return r, srv
}

func (r *webhookReceiver) all() []webhookRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]webhookRequest(nil), r.requests...)
}

func (r *webhookReceiver) names() []string {
	var out []string
	for _, req := range r.all() {
		for _, e := range req.events {
			out = append(out, e.Name)
		}
	}
	return out
}

// waitForNames polls until the receiver has seen at least n events
// (disconnect processing is asynchronous on the server side).
func waitForNames(t *testing.T, hub *sockets.Hub, r *webhookReceiver, n int) []string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if names := r.names(); len(names) >= n {
			waitWebhooks(t, hub)
			return r.names()
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d webhooks, got %v", n, r.names())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitForRequests(t *testing.T, hub *sockets.Hub, r *webhookReceiver, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(r.all()) < n {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d webhook requests, got %d", n, len(r.all()))
		}
		time.Sleep(10 * time.Millisecond)
	}
	waitWebhooks(t, hub)
}

func waitWebhooks(t *testing.T, hub *sockets.Hub) {
	t.Helper()
	done := make(chan struct{})
	go func() { hub.WaitWebhooks(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("webhook deliveries did not finish")
	}
}

type fakeRecorder struct {
	mu         sync.Mutex
	deliveries []sockets.WebhookDelivery
}

func (f *fakeRecorder) RecordWebhook(_ context.Context, d sockets.WebhookDelivery) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deliveries = append(f.deliveries, d)
	return nil
}

func webhookApp(url string, events ...string) sockets.App {
	app := testApp
	app.WebhookURL = url
	app.WebhookEvents = events
	return app
}

// --- cache channels --------------------------------------------------------

func TestCacheMissThenCachedEvent(t *testing.T) {
	_, srv := newTestServer(t)

	// Trigger before anyone subscribes: still cached.
	if status := restTrigger(t, srv, "cache-early", "headline", `{"n":1}`, ""); status != http.StatusOK {
		t.Fatalf("trigger status %d", status)
	}
	c := dial(t, srv)
	if f := c.subscribe(t, "cache-early"); f.Event != "pusher_internal:subscription_succeeded" {
		t.Fatalf("subscribe: %s", f.Event)
	}
	f := c.read(t)
	if f.Event != "headline" || f.Channel != "cache-early" || f.dataString(t) != `{"n":1}` {
		t.Fatalf("cached frame %+v data %s", f, f.Data)
	}

	// Empty cache channel: subscription_succeeded, then cache_miss.
	c2 := dial(t, srv)
	if f := c2.subscribe(t, "cache-empty"); f.Event != "pusher_internal:subscription_succeeded" {
		t.Fatalf("subscribe empty: %s", f.Event)
	}
	if f := c2.read(t); f.Event != "pusher:cache_miss" || f.Channel != "cache-empty" {
		t.Fatalf("expected cache_miss, got %+v", f)
	}

	// After a REST trigger, a new subscriber replays the event.
	restTrigger(t, srv, "cache-empty", "score", `{"v":2}`, "")
	c3 := dial(t, srv)
	c3.subscribe(t, "cache-empty")
	if f := c3.read(t); f.Event != "score" || f.dataString(t) != `{"v":2}` {
		t.Fatalf("replayed frame %+v", f)
	}
}

func TestPrivateAndPresenceCacheChannels(t *testing.T) {
	hub, srv := newTestServer(t)
	c := dial(t, srv)

	// Bad auth on private-cache is rejected like private.
	c.send(t, "pusher:subscribe", "", map[string]any{
		"channel": "private-cache-orders", "auth": testApp.Key + ":deadbeef",
	})
	if f := c.read(t); f.Event != "pusher:error" {
		t.Fatalf("expected pusher:error, got %s", f.Event)
	}
	c.read(t) // subscription_error

	if f := c.subscribe(t, "private-cache-orders"); f.Event != "pusher_internal:subscription_succeeded" {
		t.Fatalf("private-cache subscribe: %s", f.Event)
	}
	if f := c.read(t); f.Event != "pusher:cache_miss" {
		t.Fatalf("expected cache_miss, got %s", f.Event)
	}
	restTrigger(t, srv, "private-cache-orders", "order", `{"id":7}`, "")
	c2 := dial(t, srv)
	c2.subscribe(t, "private-cache-orders")
	if f := c2.read(t); f.Event != "order" || f.dataString(t) != `{"id":7}` {
		t.Fatalf("private-cache replay %+v", f)
	}

	// Presence-cache: presence payload, then cache_miss, then replay.
	p := dial(t, srv)
	f := p.subscribe(t, "presence-cache-room")
	if f.Event != "pusher_internal:subscription_succeeded" || !strings.Contains(f.dataString(t), `"presence"`) {
		t.Fatalf("presence-cache subscribe: %s %s", f.Event, f.Data)
	}
	if f := p.read(t); f.Event != "pusher:cache_miss" {
		t.Fatalf("expected presence cache_miss, got %s", f.Event)
	}
	restTrigger(t, srv, "presence-cache-room", "topic", `{"t":"x"}`, "")
	p2 := dial(t, srv)
	p2.subscribe(t, "presence-cache-room")
	if f := p2.read(t); f.Event != "topic" {
		t.Fatalf("presence-cache replay %+v", f)
	}

	// Channel types are classified with their cache variants.
	types := map[string]string{}
	for _, ch := range hub.Channels(testApp.ID, "") {
		types[ch.Name] = ch.Type
	}
	if types["private-cache-orders"] != "private-cache" || types["presence-cache-room"] != "presence-cache" {
		t.Fatalf("channel types = %v", types)
	}
}

func TestClientEventDoesNotOverwriteCache(t *testing.T) {
	_, srv := newTestServer(t)
	restTrigger(t, srv, "private-cache-room", "server-event", `{"from":"rest"}`, "")

	one := dial(t, srv)
	one.subscribe(t, "private-cache-room")
	one.read(t) // cached server-event
	two := dial(t, srv)
	two.subscribe(t, "private-cache-room")
	two.read(t)

	one.send(t, "client-typing", "private-cache-room", map[string]any{"typing": true})
	if f := two.read(t); f.Event != "client-typing" {
		t.Fatalf("client event relay: %s", f.Event)
	}

	three := dial(t, srv)
	three.subscribe(t, "private-cache-room")
	if f := three.read(t); f.Event != "server-event" || f.dataString(t) != `{"from":"rest"}` {
		t.Fatalf("cache overwritten by client event: %+v", f)
	}
}

func TestCacheTTLExpiryAndBatch(t *testing.T) {
	now := time.Now()
	cfg := sockets.Config{Now: func() time.Time { return now }}
	_, srv := newServerWith(t, testApp, cfg)

	restTrigger(t, srv, "cache-ttl", "old", `{}`, "")
	now = now.Add(31 * time.Minute)
	c := dial(t, srv)
	c.subscribe(t, "cache-ttl")
	if f := c.read(t); f.Event != "pusher:cache_miss" {
		t.Fatalf("expired cache should miss, got %s", f.Event)
	}

	// Batch triggers populate the cache too.
	payload := fmt.Sprintf(`{"batch":[{"name":"batched","channel":"cache-batch","data":"{\"b\":1}"}]}`)
	if status := restPost(t, srv, "/apps/"+testApp.ID+"/batch_events", payload); status != http.StatusOK {
		t.Fatalf("batch status %d", status)
	}
	c2 := dial(t, srv)
	c2.subscribe(t, "cache-batch")
	if f := c2.read(t); f.Event != "batched" || f.dataString(t) != `{"b":1}` {
		t.Fatalf("batch cached frame %+v", f)
	}
}

func TestDisconnectAppClearsCache(t *testing.T) {
	hub, srv := newTestServer(t)
	restTrigger(t, srv, "cache-gone", "headline", `{}`, "")
	hub.DisconnectApp(testApp.ID)
	c := dial(t, srv)
	c.subscribe(t, "cache-gone")
	if f := c.read(t); f.Event != "pusher:cache_miss" {
		t.Fatalf("cache should be cleared on disable/delete, got %s", f.Event)
	}
}

// --- webhooks --------------------------------------------------------------

func TestWebhookLifecycleEventsAndSignature(t *testing.T) {
	receiver, recvSrv := newReceiver(t)
	recorder := &fakeRecorder{}
	app := webhookApp(recvSrv.URL, sockets.WebhookEventNames...)
	hub, srv := newServerWith(t, app, sockets.Config{
		WebhookRecorder: recorder, WebhookRetryDelay: time.Millisecond,
	})

	one := dial(t, srv)
	one.subscribe(t, "presence-cache-room")
	one.read(t) // cache_miss
	waitForNames(t, hub, receiver, 3)
	if got := receiver.names(); fmt.Sprint(got) != "[channel_occupied member_added cache_miss]" {
		t.Fatalf("webhooks after subscribe = %v", got)
	}

	// Same user on a second socket: no second member_added/occupied.
	two := dial(t, srv)
	two.subscribe(t, "presence-cache-room")
	two.read(t) // cache_miss again
	waitForNames(t, hub, receiver, 4)
	if got := receiver.names(); fmt.Sprint(got) != "[channel_occupied member_added cache_miss cache_miss]" {
		t.Fatalf("webhooks after second socket = %v", got)
	}

	// Client event webhook carries channel/event/data/socket_id/user_id.
	one.send(t, "client-typing", "presence-cache-room", map[string]any{"typing": true})
	two.read(t) // relayed client event
	waitForNames(t, hub, receiver, 5)
	reqs := receiver.all()
	last := reqs[len(reqs)-1]
	if len(last.events) != 1 || last.events[0].Name != "client_event" ||
		last.events[0].Channel != "presence-cache-room" ||
		last.events[0].Event != "client-typing" ||
		last.events[0].SocketID != one.socketID ||
		last.events[0].UserID != "user-1" ||
		!strings.Contains(string(last.events[0].Data), `"typing":true`) {
		t.Fatalf("client_event webhook = %+v", last.events)
	}

	// Signature, key, content type and user agent on every request.
	for _, req := range reqs {
		mac := hmac.New(sha256.New, []byte(testApp.Secret))
		mac.Write(req.body)
		if req.header.Get("X-Pusher-Signature") != hex.EncodeToString(mac.Sum(nil)) {
			t.Fatalf("bad signature for %s", req.body)
		}
		if req.header.Get("X-Pusher-Key") != testApp.Key ||
			req.header.Get("Content-Type") != "application/json" ||
			!strings.HasPrefix(req.header.Get("User-Agent"), "ponta-socket/") {
			t.Fatalf("bad headers %v", req.header)
		}
	}

	// First socket leaves: user still present, channel still occupied.
	one.ws.Close()
	time.Sleep(200 * time.Millisecond)
	waitWebhooks(t, hub)
	if got := receiver.names(); len(got) != 5 || got[len(got)-1] != "client_event" {
		t.Fatalf("unexpected webhook after first disconnect: %v", got)
	}

	// Last socket leaves: member_removed, then channel_vacated.
	two.ws.Close()
	got := waitForNames(t, hub, receiver, 7)
	if fmt.Sprint(got[len(got)-2:]) != "[member_removed channel_vacated]" {
		t.Fatalf("webhooks after last disconnect = %v", got)
	}

	// Every delivery was recorded as success.
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if len(recorder.deliveries) != len(receiver.all()) {
		t.Fatalf("recorded %d deliveries, receiver saw %d", len(recorder.deliveries), len(receiver.all()))
	}
	for _, d := range recorder.deliveries {
		if d.Status != "success" || d.HTTPStatus != 200 || d.Attempts != 1 || d.AppID != testApp.ID {
			t.Fatalf("delivery = %+v", d)
		}
	}
	if success, failed := hub.WebhookCounters(testApp.ID); success != 7 || failed != 0 {
		t.Fatalf("webhook counters success=%d failed=%d", success, failed)
	}
}

func TestWebhookOnlyEnabledEventsSent(t *testing.T) {
	receiver, recvSrv := newReceiver(t)
	app := webhookApp(recvSrv.URL, sockets.WebhookChannelOccupied)
	hub, srv := newServerWith(t, app, sockets.Config{WebhookRetryDelay: time.Millisecond})

	c := dial(t, srv)
	c.subscribe(t, "public-news")
	c.send(t, "pusher:unsubscribe", "", map[string]any{"channel": "public-news"})
	// Give unsubscribe a moment to be processed before closing.
	time.Sleep(100 * time.Millisecond)
	c.ws.Close()
	waitWebhooks(t, hub)
	if got := receiver.names(); fmt.Sprint(got) != "[channel_occupied]" {
		t.Fatalf("only channel_occupied should be sent, got %v", got)
	}
}

func TestWebhookRetryOn5xxAndNoRetryOn4xx(t *testing.T) {
	receiver, recvSrv := newReceiver(t, 500, 200)
	recorder := &fakeRecorder{}
	app := webhookApp(recvSrv.URL, sockets.WebhookChannelOccupied)
	hub, srv := newServerWith(t, app, sockets.Config{
		WebhookRecorder: recorder, WebhookRetryDelay: time.Millisecond,
	})
	c := dial(t, srv)
	c.subscribe(t, "public-news")
	waitForRequests(t, hub, receiver, 2)
	if len(receiver.all()) != 2 {
		t.Fatalf("expected 2 attempts, got %d", len(receiver.all()))
	}
	recorder.mu.Lock()
	d := recorder.deliveries[0]
	recorder.mu.Unlock()
	if d.Status != "success" || d.Attempts != 2 || d.HTTPStatus != 200 {
		t.Fatalf("retried delivery = %+v", d)
	}

	receiver2, recvSrv2 := newReceiver(t, 400)
	recorder2 := &fakeRecorder{}
	app2 := webhookApp(recvSrv2.URL, sockets.WebhookChannelOccupied)
	hub2, srv2 := newServerWith(t, app2, sockets.Config{
		WebhookRecorder: recorder2, WebhookRetryDelay: time.Millisecond,
	})
	c2 := dial(t, srv2)
	c2.subscribe(t, "public-news")
	waitForRequests(t, hub2, receiver2, 1)
	if len(receiver2.all()) != 1 {
		t.Fatalf("4xx must not retry, got %d requests", len(receiver2.all()))
	}
	recorder2.mu.Lock()
	d2 := recorder2.deliveries[0]
	recorder2.mu.Unlock()
	if d2.Status != "failed" || d2.Attempts != 1 || d2.HTTPStatus != 400 || d2.Error == "" {
		t.Fatalf("failed delivery = %+v", d2)
	}
}
