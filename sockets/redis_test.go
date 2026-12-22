package sockets_test

// Two-hub Redis integration test. Skipped unless PONTA_TEST_REDIS_URL
// points at a throwaway Redis (the test flushes its database):
//
//	docker run --rm -p 16379:6379 redis:7-alpine
//	PONTA_TEST_REDIS_URL=redis://127.0.0.1:16379/15 go test ./sockets/ -run TestRedisScaling

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"app/sockets"
)

func subscribeAs(t *testing.T, c *client, channel, userID string) frame {
	t.Helper()
	data := map[string]any{"channel": channel}
	switch {
	case strings.HasPrefix(channel, "presence-"):
		channelData := fmt.Sprintf(`{"user_id":%q,"user_info":{"name":%q}}`, userID, userID)
		data["channel_data"] = channelData
		data["auth"] = sign(testApp.Secret, c.socketID+":"+channel+":"+channelData)
	case strings.HasPrefix(channel, "private-"):
		data["auth"] = sign(testApp.Secret, c.socketID+":"+channel)
	}
	c.send(t, "pusher:subscribe", "", data)
	return c.read(t)
}

func expectNoFrame(t *testing.T, c *client, what string) {
	t.Helper()
	c.ws.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
	if _, raw, err := c.ws.ReadMessage(); err == nil {
		t.Fatalf("unexpected frame (%s): %s", what, raw)
	}
}

func TestRedisScalingTwoNodes(t *testing.T) {
	redisURL := os.Getenv("PONTA_TEST_REDIS_URL")
	if redisURL == "" {
		t.Skip("PONTA_TEST_REDIS_URL not set")
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opts)
	if err := rdb.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("flush test redis: %v", err)
	}
	rdb.Close()

	// Webhook receiver counting events by name+channel.
	var mu sync.Mutex
	webhooks := map[string]int{}
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Events []struct {
				Name    string `json:"name"`
				Channel string `json:"channel"`
			} `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		mu.Lock()
		for _, e := range payload.Events {
			webhooks[e.Name+":"+e.Channel]++
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	app := testApp
	app.WebhookURL = receiver.URL
	app.WebhookEvents = sockets.WebhookEventNames
	lookup := fakeLookup{app: app}

	newNode := func(id string) (*sockets.Hub, *httptest.Server) {
		hub := sockets.New(sockets.Config{
			RedisURL: redisURL, NodeID: id, WebhookRetryDelay: 10 * time.Millisecond,
		}, lookup)
		mux := http.NewServeMux()
		mux.Handle("/app/", hub.WebSocketHandler())
		mux.Handle("/apps/", hub.RESTHandler())
		srv := httptest.NewServer(mux)
		t.Cleanup(srv.Close)
		t.Cleanup(hub.Close)
		return hub, srv
	}
	hubA, srvA := newNode("node-a")
	hubB, srvB := newNode("node-b")
	_ = hubB
	time.Sleep(300 * time.Millisecond) // pub/sub subscriptions up

	// Fanout: subscriber on B, REST trigger on A; A subscriber gets
	// exactly one copy (no pub/sub echo duplicate).
	aPub := dial(t, srvA)
	bPub := dial(t, srvB)
	aPub.subscribe(t, "public-news")
	bPub.subscribe(t, "public-news")
	if status := restTrigger(t, srvA, "public-news", "headline", `{"n":1}`, ""); status != http.StatusOK {
		t.Fatalf("trigger status %d", status)
	}
	if f := bPub.read(t); f.Event != "headline" {
		t.Fatalf("node B frame %s", f.Event)
	}
	if f := aPub.read(t); f.Event != "headline" {
		t.Fatalf("node A frame %s", f.Event)
	}
	expectNoFrame(t, aPub, "duplicate on origin node")
	expectNoFrame(t, bPub, "duplicate on remote node")

	// Presence across nodes: B sees A in the member hash, A gets
	// member_added, then member_removed when B disconnects.
	aPres := dial(t, srvA)
	subscribeAs(t, aPres, "presence-room", "user-a")
	bPres := dial(t, srvB)
	f := subscribeAs(t, bPres, "presence-room", "user-b")
	var succeeded struct {
		Presence struct {
			Count int      `json:"count"`
			IDs   []string `json:"ids"`
		} `json:"presence"`
	}
	if err := json.Unmarshal([]byte(f.dataString(t)), &succeeded); err != nil {
		t.Fatal(err)
	}
	if succeeded.Presence.Count != 2 {
		t.Fatalf("global presence count = %d (%v) frame=%s data=%s, want 2", succeeded.Presence.Count, succeeded.Presence.IDs, f.Event, f.dataString(t))
	}
	if f := aPres.read(t); f.Event != "pusher_internal:member_added" {
		t.Fatalf("expected cross-node member_added, got %s", f.Event)
	}

	// Whisper across nodes, no echo to sender.
	aPriv := dial(t, srvA)
	bPriv := dial(t, srvB)
	aPriv.subscribe(t, "private-chan")
	bPriv.subscribe(t, "private-chan")
	aPriv.send(t, "client-typing", "private-chan", map[string]any{"typing": true})
	if f := bPriv.read(t); f.Event != "client-typing" {
		t.Fatalf("whisper frame %s", f.Event)
	}
	expectNoFrame(t, aPriv, "whisper echo to sender")

	// Cache channel: trigger on A with no subscribers, subscribe on B.
	restTrigger(t, srvA, "cache-news", "cached-headline", `{"n":2}`, "")
	bCache := dial(t, srvB)
	bCache.subscribe(t, "cache-news")
	if f := bCache.read(t); f.Event != "cached-headline" {
		t.Fatalf("cached frame %s", f.Event)
	}
	bMiss := dial(t, srvB)
	bMiss.subscribe(t, "cache-empty")
	if f := bMiss.read(t); f.Event != "pusher:cache_miss" {
		t.Fatalf("cache miss frame %s", f.Event)
	}

	// Global views from A include B's connections/channels.
	if got := hubA.ConnectionCount(); got < 6 {
		t.Fatalf("global connection count = %d, want >= 6", got)
	}
	found := false
	for _, ch := range hubA.Channels(app.ID, "") {
		if ch.Name == "presence-room" && ch.SubscriptionCount == 2 && ch.UserCount == 2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("global channels missing presence-room x2: %+v", hubA.Channels(app.ID, ""))
	}
	body := restGet(t, srvA, "/apps/"+app.ID+"/channels/presence-room/users")
	if !strings.Contains(string(body), "user-a") || !strings.Contains(string(body), "user-b") {
		t.Fatalf("global presence users = %s", body)
	}

	// Presence leave across nodes.
	bPres.ws.Close()
	if f := aPres.read(t); f.Event != "pusher_internal:member_removed" {
		t.Fatalf("expected cross-node member_removed, got %s", f.Event)
	}

	// Terminate user signed in on B, called on A.
	bUser := dial(t, srvB)
	userData := `{"id":"user-7"}`
	bUser.send(t, "pusher:signin", "", map[string]any{
		"auth": sign(testApp.Secret, bUser.socketID+"::user::"+userData), "user_data": userData,
	})
	if f := bUser.read(t); f.Event != "pusher:signin_success" {
		t.Fatalf("signin %s", f.Event)
	}
	time.Sleep(200 * time.Millisecond) // registry sync
	if n := hubA.TerminateUser(app.ID, "user-7"); n != 1 {
		t.Fatalf("terminate count = %d, want 1", n)
	}
	if f := bUser.read(t); f.Event != "pusher:error" {
		t.Fatalf("expected termination frame on B, got %s", f.Event)
	}

	// Dashboard disconnect of a socket living on B, called on A.
	bSock := dial(t, srvB)
	time.Sleep(200 * time.Millisecond)
	if !hubA.DisconnectSocket(bSock.socketID) {
		t.Fatal("cross-node DisconnectSocket returned false")
	}
	if f := bSock.read(t); f.Event != "pusher:error" {
		t.Fatalf("expected disconnect frame on B, got %s", f.Event)
	}

	// Webhooks: exactly once per transition despite two nodes.
	hubA.WaitWebhooks()
	hubB.WaitWebhooks()
	mu.Lock()
	for key, want := range map[string]int{
		"channel_occupied:public-news":   1,
		"channel_occupied:presence-room": 1,
		"member_added:presence-room":     2,
		"member_removed:presence-room":   1,
		"client_event:private-chan":      1,
		"cache_miss:cache-empty":         1,
	} {
		if webhooks[key] != want {
			t.Fatalf("webhook %s = %d, want %d (all: %v)", key, webhooks[key], want, webhooks)
		}
	}
	mu.Unlock()

	// Disable/delete app on A closes sockets on B and clears cache.
	hubA.DisconnectApp(app.ID)
	if f := bCache.read(t); f.Event != "pusher:error" {
		t.Fatalf("expected app-disable frame on B, got %s", f.Event)
	}
	bAfter := dial(t, srvB)
	bAfter.subscribe(t, "cache-news")
	if f := bAfter.read(t); f.Event != "pusher:cache_miss" {
		t.Fatalf("cache should be cleared cross-node, got %s", f.Event)
	}
}
