package sockets

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     func(r *http.Request) bool { return true }, // checked per-app before upgrade
}

// subscription is one channel membership of a connection.
type subscription struct {
	channel   string
	userID    string          // presence only
	userInfo  json.RawMessage // presence only
	createdAt time.Time
}

// connection is one WebSocket client.
type connection struct {
	hub         *Hub
	ctx         context.Context
	ws          *websocket.Conn
	socketID    string
	appID       string
	remoteIP    string
	userAgent   string
	connectedAt time.Time

	send      chan []byte
	closeOnce sync.Once
	done      chan struct{}

	mu       sync.Mutex
	app      App    // last known app config, refreshed on every client frame
	userID   string // from pusher:signin
	userData json.RawMessage
	subs     map[string]*subscription
}

func (c *connection) setApp(app App) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.app = app
}

// appSnapshot returns the last known app config. Webhooks fired by a
// disconnect use it, so disabling/deleting an app still reports the
// channel_vacated / member_removed it caused.
func (c *connection) appSnapshot() App {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.app
}

func (c *connection) subscription(channel string) *subscription {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.subs[channel]
}

func (c *connection) effectiveUserID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.userID != "" {
		return c.userID
	}
	for _, sub := range c.subs {
		if sub.userID != "" {
			return sub.userID
		}
	}
	return ""
}

func (c *connection) enqueue(msg []byte) bool {
	select {
	case c.send <- msg:
		return true
	case <-c.done:
		return false
	default:
		// Slow consumer: drop the connection rather than block publishers.
		go c.close()
		return false
	}
}

func (c *connection) sendEvent(event, channel string, data json.RawMessage) {
	msg, err := marshalMessage(event, channel, data)
	if err == nil {
		c.enqueue(msg)
	}
}

func (c *connection) sendError(code int, message string) {
	data, _ := json.Marshal(map[string]any{"code": code, "message": message})
	c.sendEvent("pusher:error", "", data)
}

// closeWithError sends a pusher:error then closes, giving the write pump
// a brief moment to flush.
func (c *connection) closeWithError(code int, message string) {
	c.sendError(code, message)
	go func() {
		time.Sleep(100 * time.Millisecond)
		c.close()
	}()
}

func (c *connection) close() {
	c.closeOnce.Do(func() {
		close(c.done)
		c.ws.Close()
	})
}

// ConnectionInfo is the dashboard view of a connection.
type ConnectionInfo struct {
	SocketID    string    `json:"socket_id"`
	AppID       string    `json:"app_id"`
	UserID      string    `json:"user_id,omitempty"`
	IP          string    `json:"ip"`
	UserAgent   string    `json:"user_agent"`
	ConnectedAt time.Time `json:"connected_at"`
	Channels    []string  `json:"channels"`
}

func (c *connection) info() ConnectionInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	channels := make([]string, 0, len(c.subs))
	userID := c.userID
	for name, sub := range c.subs {
		channels = append(channels, name)
		if userID == "" {
			userID = sub.userID
		}
	}
	sort.Strings(channels)
	return ConnectionInfo{
		SocketID: c.socketID, AppID: c.appID, UserID: userID,
		IP: c.remoteIP, UserAgent: c.userAgent,
		ConnectedAt: c.connectedAt, Channels: channels,
	}
}

// Connections lists live connections, optionally for one app. With
// Redis scaling this is the global registry across nodes.
func (s *Hub) Connections(appID string) []ConnectionInfo {
	if entries, ok := s.registryEntries(); ok {
		out := make([]ConnectionInfo, 0, len(entries))
		for _, e := range entries {
			if appID == "" || e.Info.AppID == appID {
				out = append(out, e.Info)
			}
		}
		return out
	}
	s.mu.RLock()
	conns := make([]*connection, 0, len(s.conns))
	for _, c := range s.conns {
		if appID == "" || c.appID == appID {
			conns = append(conns, c)
		}
	}
	s.mu.RUnlock()
	out := make([]ConnectionInfo, 0, len(conns))
	for _, c := range conns {
		out = append(out, c.info())
	}
	return out
}

// --- HTTP entry ----------------------------------------------------------

func (s *Hub) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	appKey := strings.TrimPrefix(r.URL.Path, "/app/")
	appKey = strings.TrimSuffix(appKey, "/")
	app, ok := s.lookup.ByKey(r.Context(), appKey)
	if !ok || appKey == "" {
		http.Error(w, "unknown app key", http.StatusNotFound)
		return
	}
	if !app.Enabled {
		http.Error(w, "app disabled", http.StatusForbidden)
		return
	}
	if !originAllowed(app, r.Header.Get("Origin")) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	if app.MaxConnections > 0 && int64(s.AppConnectionCount(app.ID)) >= app.MaxConnections {
		http.Error(w, "connection limit reached", http.StatusServiceUnavailable)
		return
	}

	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	maxMsg := app.MaxMessageSize
	if maxMsg <= 0 {
		maxMsg = 10240
	}
	ws.SetReadLimit(int64(maxMsg) + 4096) // frame overhead headroom

	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		ip = strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	conn := &connection{
		hub:         s,
		app:         app,
		ctx:         r.Context(),
		ws:          ws,
		socketID:    fmt.Sprintf("%d.%d", time.Now().UnixNano()/1e6, randomUint32()),
		appID:       app.ID,
		remoteIP:    ip,
		userAgent:   r.UserAgent(),
		connectedAt: time.Now().UTC(),
		send:        make(chan []byte, 256),
		done:        make(chan struct{}),
		subs:        make(map[string]*subscription),
	}

	s.mu.Lock()
	s.conns[conn.socketID] = conn
	s.mu.Unlock()
	s.registrySync(conn)

	go conn.writePump()
	conn.sendEvent("pusher:connection_established", "", dataString(map[string]any{
		"socket_id":        conn.socketID,
		"activity_timeout": s.cfg.ActivityTimeout,
	}))
	conn.readPump(app) // blocks until disconnect
	s.removeConnection(conn)
}

func randomUint32() uint32 {
	b := randomHex(4)
	var n uint32
	fmt.Sscanf(b, "%08x", &n)
	return n
}

func (s *Hub) removeConnection(c *connection) {
	s.mu.Lock()
	delete(s.conns, c.socketID)
	s.mu.Unlock()

	c.mu.Lock()
	subs := make([]*subscription, 0, len(c.subs))
	for _, sub := range c.subs {
		subs = append(subs, sub)
	}
	c.subs = make(map[string]*subscription)
	c.mu.Unlock()

	app := c.appSnapshot()
	for _, sub := range subs {
		s.unsubscribe(c, sub, app)
	}
	s.registryDelete(c.socketID)
	c.close()
}

// --- pumps ---------------------------------------------------------------

func (c *connection) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case msg := <-c.send:
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.ws.WriteMessage(websocket.TextMessage, msg); err != nil {
				c.close()
				return
			}
		case <-ticker.C:
			c.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.ws.WriteMessage(websocket.PingMessage, nil); err != nil {
				c.close()
				return
			}
		case <-c.done:
			return
		}
	}
}

type clientFrame struct {
	Event   string          `json:"event"`
	Channel string          `json:"channel"`
	Data    json.RawMessage `json:"data"`
}

func (c *connection) readPump(app App) {
	idle := time.Duration(c.hub.cfg.ActivityTimeout+60) * time.Second
	c.ws.SetReadDeadline(time.Now().Add(idle))
	c.ws.SetPongHandler(func(string) error {
		return c.ws.SetReadDeadline(time.Now().Add(idle))
	})
	for {
		_, raw, err := c.ws.ReadMessage()
		if err != nil {
			return
		}
		c.ws.SetReadDeadline(time.Now().Add(idle))
		c.hub.countIn(c.appID)

		var frame clientFrame
		if err := json.Unmarshal(raw, &frame); err != nil {
			c.sendError(4200, "Invalid message format")
			continue
		}
		// Refresh app (secret rotation / disable takes effect live).
		if fresh, ok := c.hub.lookup.ByID(c.ctx, c.appID); ok {
			app = fresh
			c.setApp(app)
		}
		switch {
		case frame.Event == "pusher:ping":
			c.sendEvent("pusher:pong", "", json.RawMessage(`{}`))
		case frame.Event == "pusher:subscribe":
			c.handleSubscribe(app, frame.Data)
		case frame.Event == "pusher:unsubscribe":
			c.handleUnsubscribe(app, frame.Data)
		case frame.Event == "pusher:signin":
			c.handleSignin(app, frame.Data)
		case strings.HasPrefix(frame.Event, "client-"):
			c.handleClientEvent(app, frame)
		default:
			c.sendError(4200, "Unknown event: "+frame.Event)
		}
	}
}

// --- subscribe / unsubscribe ---------------------------------------------

type subscribeData struct {
	Channel     string `json:"channel"`
	Auth        string `json:"auth"`
	ChannelData string `json:"channel_data"`
}

func parseData(raw json.RawMessage, v any) error {
	// Pusher clients send data either as an object or a JSON string.
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return json.Unmarshal([]byte(asString), v)
	}
	return json.Unmarshal(raw, v)
}

func (c *connection) handleSubscribe(app App, raw json.RawMessage) {
	var data subscribeData
	if err := parseData(raw, &data); err != nil || data.Channel == "" {
		c.sendError(4200, "Invalid subscribe data")
		return
	}
	channel := data.Channel

	if isPrivateChannel(channel) || isPresenceChannel(channel) {
		if !verifyChannelAuth(app, c.socketID, channel, data.ChannelData, data.Auth) {
			c.sendError(4009, "Invalid channel auth")
			// pusher-js surfaces this as subscription_error on the channel.
			c.sendEvent("pusher:subscription_error", channel, dataString(map[string]any{
				"type": "AuthError", "error": "Invalid channel auth", "status": 403,
			}))
			return
		}
	}

	sub := &subscription{channel: channel, createdAt: time.Now()}
	if isPresenceChannel(channel) {
		var cd struct {
			UserID   any             `json:"user_id"`
			UserInfo json.RawMessage `json:"user_info"`
		}
		if err := json.Unmarshal([]byte(data.ChannelData), &cd); err != nil || cd.UserID == nil {
			c.sendError(4200, "Presence channel_data must contain user_id")
			return
		}
		sub.userID = fmt.Sprintf("%v", cd.UserID)
		sub.userInfo = cd.UserInfo
	}

	c.mu.Lock()
	if _, already := c.subs[channel]; already {
		c.mu.Unlock()
		c.sendSubscriptionSucceeded(sub)
		return
	}
	if app.MaxChannelsPerConnection > 0 && int64(len(c.subs)) >= app.MaxChannelsPerConnection {
		c.mu.Unlock()
		c.sendError(4301, "Channel limit reached for this connection")
		return
	}
	c.subs[channel] = sub
	c.mu.Unlock()

	s := c.hub
	s.mu.Lock()
	if s.channels[c.appID] == nil {
		s.channels[c.appID] = make(map[string]map[string]*connection)
	}
	if s.channels[c.appID][channel] == nil {
		s.channels[c.appID][channel] = make(map[string]*connection)
	}
	occupied := len(s.channels[c.appID][channel]) == 0
	// Presence: is this user already present via another socket?
	userAlreadyPresent := false
	if isPresenceChannel(channel) {
		for _, other := range s.channels[c.appID][channel] {
			if os := other.subscription(channel); os != nil && os.userID == sub.userID {
				userAlreadyPresent = true
			}
		}
	}
	s.channels[c.appID][channel][c.socketID] = c
	s.mu.Unlock()

	// With Redis, occupied / first-presence-user are global
	// transitions decided atomically in Redis; local values above
	// are the single-node (or degraded) fallback.
	if occ, first, ok := s.clusterSubscribe(c, sub, app); ok {
		occupied = occ
		userAlreadyPresent = !first
	}

	c.sendSubscriptionSucceeded(sub)

	if occupied {
		s.emitWebhook(app, WebhookEvent{Name: WebhookChannelOccupied, Channel: channel})
	}
	if isPresenceChannel(channel) && !userAlreadyPresent {
		s.Publish(c.appID, channel, "pusher_internal:member_added",
			dataString(memberPayload(sub)), c.socketID, "system")
		s.emitWebhook(app, WebhookEvent{
			Name: WebhookMemberAdded, Channel: channel, UserID: sub.userID,
		})
	}
	if isCacheChannel(channel) {
		c.deliverCached(app, channel)
	}
}

func memberPayload(sub *subscription) map[string]any {
	payload := map[string]any{"user_id": sub.userID}
	if len(sub.userInfo) > 0 {
		payload["user_info"] = sub.userInfo
	}
	return payload
}

func (c *connection) sendSubscriptionSucceeded(sub *subscription) {
	if !isPresenceChannel(sub.channel) {
		c.sendEvent("pusher_internal:subscription_succeeded", sub.channel, dataString(map[string]any{}))
		return
	}
	// Build presence hash from all current members (global with Redis).
	s := c.hub
	if members, ok := s.presenceMembers(c.appID, sub.channel); ok {
		ids := make([]string, 0, len(members))
		for id := range members {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		c.sendEvent("pusher_internal:subscription_succeeded", sub.channel, dataString(map[string]any{
			"presence": map[string]any{"count": len(ids), "ids": ids, "hash": members},
		}))
		return
	}
	s.mu.RLock()
	members := map[string]json.RawMessage{}
	if chans, ok := s.channels[c.appID]; ok {
		for _, other := range chans[sub.channel] {
			if os := other.subscription(sub.channel); os != nil && os.userID != "" {
				info := os.userInfo
				if len(info) == 0 {
					info = json.RawMessage(`{}`)
				}
				members[os.userID] = info
			}
		}
	}
	s.mu.RUnlock()

	ids := make([]string, 0, len(members))
	for id := range members {
		ids = append(ids, id)
	}
	c.sendEvent("pusher_internal:subscription_succeeded", sub.channel, dataString(map[string]any{
		"presence": map[string]any{
			"count": len(ids),
			"ids":   ids,
			"hash":  members,
		},
	}))
}

func (c *connection) handleUnsubscribe(app App, raw json.RawMessage) {
	var data struct {
		Channel string `json:"channel"`
	}
	if err := parseData(raw, &data); err != nil || data.Channel == "" {
		return
	}
	c.mu.Lock()
	sub, ok := c.subs[data.Channel]
	if ok {
		delete(c.subs, data.Channel)
	}
	c.mu.Unlock()
	if ok {
		c.hub.unsubscribe(c, sub, app)
	}
}

// unsubscribe removes membership, firing presence member_removed when
// the user's last socket leaves and channel_vacated when the channel
// empties — whatever caused it (unsubscribe, disconnect, dashboard
// kick, terminate, app disable/delete).
func (s *Hub) unsubscribe(c *connection, sub *subscription, app App) {
	s.mu.Lock()
	removed := false
	vacated := false
	userStillPresent := false
	if chans, ok := s.channels[c.appID]; ok {
		if subs, ok := chans[sub.channel]; ok {
			if _, member := subs[c.socketID]; member {
				removed = true
				delete(subs, c.socketID)
				if isPresenceChannel(sub.channel) {
					for _, other := range subs {
						if os := other.subscription(sub.channel); os != nil && os.userID == sub.userID {
							userStillPresent = true
						}
					}
				}
				if len(subs) == 0 {
					delete(chans, sub.channel)
					vacated = true
				}
			}
		}
	}
	s.mu.Unlock()
	if !removed {
		return
	}
	if vac, gone, ok := s.clusterUnsubscribe(c, sub); ok {
		vacated = vac
		userStillPresent = !gone
	}

	if isPresenceChannel(sub.channel) && !userStillPresent {
		s.Publish(c.appID, sub.channel, "pusher_internal:member_removed",
			dataString(map[string]any{"user_id": sub.userID}), c.socketID, "system")
		s.emitWebhook(app, WebhookEvent{
			Name: WebhookMemberRemoved, Channel: sub.channel, UserID: sub.userID,
		})
	}
	if vacated {
		s.emitWebhook(app, WebhookEvent{Name: WebhookChannelVacated, Channel: sub.channel})
	}
}

// --- signin & client events ----------------------------------------------

func (c *connection) handleSignin(app App, raw json.RawMessage) {
	var data struct {
		Auth     string `json:"auth"`
		UserData string `json:"user_data"`
	}
	if err := parseData(raw, &data); err != nil || data.UserData == "" {
		c.sendError(4200, "Invalid signin data")
		return
	}
	if !verifySigninAuth(app, c.socketID, data.UserData, data.Auth) {
		c.sendError(4009, "Invalid signin auth")
		return
	}
	var ud struct {
		ID any `json:"id"`
	}
	if err := json.Unmarshal([]byte(data.UserData), &ud); err != nil || ud.ID == nil {
		c.sendError(4200, "user_data must contain id")
		return
	}
	c.mu.Lock()
	c.userID = fmt.Sprintf("%v", ud.ID)
	c.userData = json.RawMessage(data.UserData)
	c.mu.Unlock()
	c.hub.registrySync(c)

	c.sendEvent("pusher:signin_success", "", dataString(map[string]any{
		"user_data": data.UserData,
	}))
}

func (c *connection) handleClientEvent(app App, frame clientFrame) {
	if !isPrivateChannel(frame.Channel) && !isPresenceChannel(frame.Channel) {
		c.sendError(4301, "Client events are only allowed on private and presence channels")
		return
	}
	sub := c.subscription(frame.Channel)
	if sub == nil {
		c.sendError(4301, "Not subscribed to channel "+frame.Channel)
		return
	}
	data := frame.Data
	if len(data) == 0 {
		data = json.RawMessage(`{}`)
	}
	c.hub.Publish(c.appID, frame.Channel, frame.Event, data, c.socketID, "client")
	ev := WebhookEvent{
		Name: WebhookClientEvent, Channel: frame.Channel,
		Event: frame.Event, Data: data, SocketID: c.socketID,
	}
	if isPresenceChannel(frame.Channel) {
		ev.UserID = sub.userID
	}
	c.hub.emitWebhook(app, ev)
}
