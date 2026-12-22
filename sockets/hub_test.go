package sockets_test

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"app/sockets"
)

type fakeLookup struct{ app sockets.App }

func (f fakeLookup) ByKey(_ context.Context, key string) (sockets.App, bool) {
	return f.app, key == f.app.Key
}
func (f fakeLookup) ByID(_ context.Context, id string) (sockets.App, bool) {
	return f.app, id == f.app.ID
}

var testApp = sockets.App{
	ID: "test-app-id", Key: "test-key", Secret: "test-secret", Name: "Test",
	AllowedOrigins: []string{"*"}, Enabled: true,
	MaxChannelsPerConnection: 100, MaxMessageSize: 10240,
}

func newTestServer(t *testing.T) (*sockets.Hub, *httptest.Server) {
	t.Helper()
	hub := sockets.New(sockets.Config{}, fakeLookup{app: testApp})
	mux := http.NewServeMux()
	mux.Handle("/app/", hub.WebSocketHandler())
	mux.Handle("/apps/", hub.RESTHandler())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return hub, srv
}

type frame struct {
	Event   string          `json:"event"`
	Channel string          `json:"channel"`
	Data    json.RawMessage `json:"data"`
}

func (f frame) dataString(t *testing.T) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(f.Data, &s); err != nil {
		t.Fatalf("data is not a string: %s", f.Data)
	}
	return s
}

type client struct {
	ws       *websocket.Conn
	socketID string
}

func dial(t *testing.T, srv *httptest.Server) *client {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/app/" + testApp.Key + "?protocol=7&client=go-test&version=1.0"
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { ws.Close() })
	c := &client{ws: ws}
	f := c.read(t)
	if f.Event != "pusher:connection_established" {
		t.Fatalf("expected connection_established, got %s", f.Event)
	}
	var data struct {
		SocketID        string `json:"socket_id"`
		ActivityTimeout int    `json:"activity_timeout"`
	}
	if err := json.Unmarshal([]byte(f.dataString(t)), &data); err != nil {
		t.Fatal(err)
	}
	c.socketID = data.SocketID
	if c.socketID == "" || data.ActivityTimeout == 0 {
		t.Fatalf("bad connection_established: %+v", data)
	}
	return c
}

func (c *client) read(t *testing.T) frame {
	t.Helper()
	c.ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, raw, err := c.ws.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var f frame
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("unmarshal %s: %v", raw, err)
	}
	return f
}

func (c *client) send(t *testing.T, event, channel string, data any) {
	t.Helper()
	msg := map[string]any{"event": event, "data": data}
	if channel != "" {
		msg["channel"] = channel
	}
	if err := c.ws.WriteJSON(msg); err != nil {
		t.Fatalf("send: %v", err)
	}
}

func sign(secret, message string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(message))
	return testApp.Key + ":" + hex.EncodeToString(mac.Sum(nil))
}

func (c *client) subscribe(t *testing.T, channel string) frame {
	t.Helper()
	data := map[string]any{"channel": channel}
	switch {
	case strings.HasPrefix(channel, "presence-"):
		channelData := `{"user_id":"user-1","user_info":{"name":"One"}}`
		data["channel_data"] = channelData
		data["auth"] = sign(testApp.Secret, c.socketID+":"+channel+":"+channelData)
	case strings.HasPrefix(channel, "private-"):
		data["auth"] = sign(testApp.Secret, c.socketID+":"+channel)
	}
	c.send(t, "pusher:subscribe", "", data)
	return c.read(t)
}

func TestPublicSubscribeAndRESTTrigger(t *testing.T) {
	_, srv := newTestServer(t)
	c := dial(t, srv)
	if f := c.subscribe(t, "public-news"); f.Event != "pusher_internal:subscription_succeeded" {
		t.Fatalf("subscribe: %s", f.Event)
	}
	status := restTrigger(t, srv, "public-news", "headline", `{"title":"hi"}`, "")
	if status != http.StatusOK {
		t.Fatalf("trigger status %d", status)
	}
	f := c.read(t)
	if f.Event != "headline" || f.Channel != "public-news" {
		t.Fatalf("unexpected frame %+v", f)
	}
	if got := f.dataString(t); got != `{"title":"hi"}` {
		t.Fatalf("data = %s", got)
	}
}

func TestPrivateChannelAuth(t *testing.T) {
	_, srv := newTestServer(t)
	c := dial(t, srv)

	// Bad auth is rejected.
	c.send(t, "pusher:subscribe", "", map[string]any{
		"channel": "private-orders", "auth": testApp.Key + ":deadbeef",
	})
	f := c.read(t)
	if f.Event != "pusher:error" {
		t.Fatalf("expected pusher:error, got %s", f.Event)
	}
	f = c.read(t)
	if f.Event != "pusher:subscription_error" {
		t.Fatalf("expected subscription_error, got %s", f.Event)
	}

	// Good auth succeeds.
	if f := c.subscribe(t, "private-orders"); f.Event != "pusher_internal:subscription_succeeded" {
		t.Fatalf("valid subscribe: %s", f.Event)
	}
}

func TestPresenceMembersAndClientEvent(t *testing.T) {
	_, srv := newTestServer(t)
	one := dial(t, srv)
	f := one.subscribe(t, "presence-room")
	if f.Event != "pusher_internal:subscription_succeeded" {
		t.Fatalf("presence subscribe: %s", f.Event)
	}
	var succeeded struct {
		Presence struct {
			Count int      `json:"count"`
			IDs   []string `json:"ids"`
		} `json:"presence"`
	}
	if err := json.Unmarshal([]byte(f.dataString(t)), &succeeded); err != nil {
		t.Fatal(err)
	}
	if succeeded.Presence.Count != 1 || succeeded.Presence.IDs[0] != "user-1" {
		t.Fatalf("presence = %+v", succeeded.Presence)
	}

	two := dial(t, srv)
	channelData := `{"user_id":"user-2","user_info":{"name":"Two"}}`
	two.send(t, "pusher:subscribe", "", map[string]any{
		"channel": "presence-room", "channel_data": channelData,
		"auth": sign(testApp.Secret, two.socketID+":presence-room:"+channelData),
	})
	if f := two.read(t); f.Event != "pusher_internal:subscription_succeeded" {
		t.Fatalf("second presence subscribe: %s", f.Event)
	}
	if f := one.read(t); f.Event != "pusher_internal:member_added" {
		t.Fatalf("expected member_added, got %s", f.Event)
	}

	// Client events relay to other subscribers only.
	one.send(t, "client-typing", "presence-room", map[string]any{"typing": true})
	f = two.read(t)
	if f.Event != "client-typing" || f.Channel != "presence-room" {
		t.Fatalf("client event frame %+v", f)
	}

	// Member removed on disconnect.
	two.ws.Close()
	if f := one.read(t); f.Event != "pusher_internal:member_removed" {
		t.Fatalf("expected member_removed, got %s", f.Event)
	}
}

func TestPingPong(t *testing.T) {
	_, srv := newTestServer(t)
	c := dial(t, srv)
	c.send(t, "pusher:ping", "", map[string]any{})
	if f := c.read(t); f.Event != "pusher:pong" {
		t.Fatalf("expected pong, got %s", f.Event)
	}
}

func TestSigninAndTerminateUser(t *testing.T) {
	hub, srv := newTestServer(t)
	c := dial(t, srv)
	userData := `{"id":"user-9","name":"Nine"}`
	c.send(t, "pusher:signin", "", map[string]any{
		"auth": sign(testApp.Secret, c.socketID+"::user::"+userData), "user_data": userData,
	})
	if f := c.read(t); f.Event != "pusher:signin_success" {
		t.Fatalf("signin: %s", f.Event)
	}
	if n := hub.TerminateUser(testApp.ID, "user-9"); n != 1 {
		t.Fatalf("terminated %d, want 1", n)
	}
	f := c.read(t)
	if f.Event != "pusher:error" {
		t.Fatalf("expected termination error frame, got %s", f.Event)
	}
}

func TestRESTChannelsAndBatch(t *testing.T) {
	_, srv := newTestServer(t)
	c := dial(t, srv)
	c.subscribe(t, "public-news")
	c.subscribe(t, "presence-room")

	body := restGet(t, srv, "/apps/"+testApp.ID+"/channels?info=subscription_count")
	var channels struct {
		Channels map[string]struct {
			SubscriptionCount int `json:"subscription_count"`
		} `json:"channels"`
	}
	if err := json.Unmarshal(body, &channels); err != nil {
		t.Fatal(err)
	}
	if channels.Channels["public-news"].SubscriptionCount != 1 {
		t.Fatalf("channels = %+v", channels)
	}

	body = restGet(t, srv, "/apps/"+testApp.ID+"/channels/presence-room/users")
	if !strings.Contains(string(body), `"user-1"`) {
		t.Fatalf("presence users = %s", body)
	}

	// Batch trigger delivers both events.
	payload := fmt.Sprintf(`{"batch":[{"name":"one","channel":"public-news","data":"{}"},{"name":"two","channel":"public-news","data":"{}"}]}`)
	if status := restPost(t, srv, "/apps/"+testApp.ID+"/batch_events", payload); status != http.StatusOK {
		t.Fatalf("batch status %d", status)
	}
	if f := c.read(t); f.Event != "one" {
		t.Fatalf("batch first = %s", f.Event)
	}
	if f := c.read(t); f.Event != "two" {
		t.Fatalf("batch second = %s", f.Event)
	}
}

func TestRESTBadSignatureRejected(t *testing.T) {
	_, srv := newTestServer(t)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/apps/"+testApp.ID+"/events?auth_key="+testApp.Key+"&auth_timestamp=1&auth_version=1.0&auth_signature=bad", strings.NewReader(`{}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}
}

// --- signed REST helpers ---------------------------------------------------

func signedURL(srv *httptest.Server, method, path string, body []byte) string {
	u, _ := url.Parse(srv.URL + path)
	q := u.Query()
	q.Set("auth_key", testApp.Key)
	q.Set("auth_timestamp", fmt.Sprint(time.Now().Unix()))
	q.Set("auth_version", "1.0")
	if method == http.MethodPost && len(body) > 0 {
		sum := md5.Sum(body)
		q.Set("body_md5", hex.EncodeToString(sum[:]))
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+q.Get(k))
	}
	mac := hmac.New(sha256.New, []byte(testApp.Secret))
	mac.Write([]byte(method + "\n" + u.Path + "\n" + strings.Join(parts, "&")))
	q.Set("auth_signature", hex.EncodeToString(mac.Sum(nil)))
	u.RawQuery = q.Encode()
	return u.String()
}

func restTrigger(t *testing.T, srv *httptest.Server, channel, event, data, socketID string) int {
	t.Helper()
	payload := fmt.Sprintf(`{"name":%q,"channel":%q,"data":%q,"socket_id":%q}`, event, channel, data, socketID)
	return restPost(t, srv, "/apps/"+testApp.ID+"/events", payload)
}

func restPost(t *testing.T, srv *httptest.Server, path, payload string) int {
	t.Helper()
	resp, err := http.Post(signedURL(srv, http.MethodPost, path, []byte(payload)), "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func restGet(t *testing.T, srv *httptest.Server, path string) []byte {
	t.Helper()
	resp, err := http.Get(signedURL(srv, http.MethodGet, path, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET %s -> %d %s", path, resp.StatusCode, body)
	}
	return body
}
