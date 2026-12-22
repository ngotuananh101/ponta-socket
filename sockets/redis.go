package sockets

// Optional Redis scaling: when Config.RedisURL is set, several hub
// instances sharing one Redis behave as one system.
//
//   - Event fanout and control messages (terminate/disconnect) travel
//     over one pub/sub channel; the origin node delivers locally and
//     receivers ignore their own messages, so nothing is duplicated.
//   - Channel membership and presence live in sorted sets scored by
//     expiry. Nodes heartbeat-refresh their sockets; a sweeper prunes
//     expired members and fires member_removed / channel_vacated
//     exactly once (atomic Lua transitions) when a node dies.
//   - A connection registry (one TTL key per socket) backs the global
//     dashboard/REST views; node stats keys aggregate counters.
//   - Cache channels store their event in Redis with the same TTL.
//   - Webhooks go through a Redis Stream consumer group, so a job
//     survives the node that produced it (pending entries are
//     reclaimed by other nodes).
//
// Without RedisURL none of this runs and the hub is the original
// single-node in-process implementation. If Redis becomes unreachable
// the hub degrades to local-only behaviour and logs it; go-redis
// reconnects automatically and pub/sub resubscribes.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	redisPrefix      = "ponta-socket:"
	redisBusChannel  = redisPrefix + "bus"
	redisWebhookKey  = redisPrefix + "webhooks"
	redisWebhookGrp  = "ponta-socket"
	memberTTL        = 20 * time.Second
	heartbeatEvery   = 5 * time.Second
	redisOpTimeout   = 2 * time.Second
	webhookClaimIdle = 60 * time.Second
)

type cluster struct {
	rdb    *redis.Client
	nodeID string
	ctx    context.Context
	cancel context.CancelFunc
	busOut chan busMessage
	wg     sync.WaitGroup
}

type busMessage struct {
	Origin  string          `json:"origin"`
	Kind    string          `json:"kind"` // event | disconnect_socket | terminate_user | disconnect_app
	AppID   string          `json:"app_id,omitempty"`
	Channel string          `json:"channel,omitempty"`
	Event   string          `json:"event,omitempty"`
	Data    json.RawMessage `json:"data,omitempty"`
	Exclude string          `json:"exclude,omitempty"`
	Source  string          `json:"source,omitempty"`
	Socket  string          `json:"socket_id,omitempty"`
	UserID  string          `json:"user_id,omitempty"`
	// Ts is the origin publish time (unix ms). Presence join/leave
	// events are only delivered to subscriptions that already
	// existed then, so a late bus delivery cannot tell a new
	// subscriber about a member already in its presence hash.
	Ts int64 `json:"ts,omitempty"`
}

func enc(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
func dec(s string) string {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return s
	}
	return string(b)
}

func connKey(socketID string) string { return redisPrefix + "conn:" + socketID }
func nodeKey(nodeID string) string   { return redisPrefix + "node:" + nodeID }
func chanKey(appID, channel string) string {
	return redisPrefix + "app:" + appID + ":chan:" + enc(channel)
}
func presKey(appID, channel, userID string) string {
	return redisPrefix + "app:" + appID + ":pres:" + enc(channel) + ":" + enc(userID)
}
func membersKey(appID, channel string) string {
	return redisPrefix + "app:" + appID + ":members:" + enc(channel)
}
func cacheKey(appID, channel string) string {
	return redisPrefix + "app:" + appID + ":cache:" + enc(channel)
}

// startCluster connects to Redis and launches the background loops. A
// bad URL is a configuration error worth failing loudly on; a Redis
// that is merely down right now is not — the hub starts degraded and
// recovers when Redis appears.
func (h *Hub) startCluster() {
	opts, err := redis.ParseURL(h.cfg.RedisURL)
	if err != nil {
		log.Printf("sockets: invalid REDIS_URL, scaling disabled: %v", err)
		return
	}
	opts.DialTimeout = redisOpTimeout
	opts.ReadTimeout = 5 * time.Second
	opts.WriteTimeout = redisOpTimeout
	opts.MaxRetries = 2
	nodeID := h.cfg.NodeID
	if nodeID == "" {
		host, _ := os.Hostname()
		nodeID = host + "-" + randomHex(4)
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &cluster{
		rdb: redis.NewClient(opts), nodeID: nodeID,
		ctx: ctx, cancel: cancel, busOut: make(chan busMessage, 1024),
	}
	h.cluster = c
	pingCtx, pingCancel := context.WithTimeout(ctx, redisOpTimeout)
	if err := c.rdb.Ping(pingCtx).Err(); err != nil {
		log.Printf("sockets: redis unreachable at startup, running degraded until it appears: %v", err)
	} else {
		log.Printf("sockets: redis scaling enabled, node %s", nodeID)
	}
	pingCancel()
	c.wg.Add(4)
	go c.busPublisher(h)
	go c.busSubscriber(h)
	go c.heartbeatLoop(h)
	go c.webhookWorker(h)
}

// Close stops cluster background work. Single-node hubs: no-op.
func (h *Hub) Close() {
	if h.cluster == nil {
		return
	}
	h.cluster.cancel()
	h.cluster.wg.Wait()
	_ = h.cluster.rdb.Close()
}

func (c *cluster) opCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.ctx, redisOpTimeout)
}

// publishBus queues a message for other nodes, preserving per-node
// order. Never blocks the caller.
func (h *Hub) publishBus(msg busMessage) {
	if h.cluster == nil {
		return
	}
	msg.Origin = h.cluster.nodeID
	select {
	case h.cluster.busOut <- msg:
	default:
		log.Printf("sockets: redis bus queue full, dropping %s for app %s", msg.Kind, msg.AppID)
	}
}

func (c *cluster) busPublisher(h *Hub) {
	defer c.wg.Done()
	for {
		select {
		case <-c.ctx.Done():
			return
		case msg := <-c.busOut:
			raw, err := json.Marshal(msg)
			if err != nil {
				continue
			}
			ctx, cancel := c.opCtx()
			if err := c.rdb.Publish(ctx, redisBusChannel, raw).Err(); err != nil {
				log.Printf("sockets: redis publish failed (degraded): %v", err)
			}
			cancel()
		}
	}
}

func (c *cluster) busSubscriber(h *Hub) {
	defer c.wg.Done()
	for c.ctx.Err() == nil {
		sub := c.rdb.Subscribe(c.ctx, redisBusChannel)
		_, err := sub.Receive(c.ctx)
		if err != nil {
			_ = sub.Close()
			if c.ctx.Err() == nil {
				log.Printf("sockets: redis subscribe failed, retrying: %v", err)
				select {
				case <-c.ctx.Done():
					return
				case <-time.After(2 * time.Second):
				}
			}
			continue
		}
		ch := sub.Channel()
	loop:
		for {
			select {
			case <-c.ctx.Done():
				_ = sub.Close()
				return
			case m, ok := <-ch:
				if !ok {
					break loop
				}
				var msg busMessage
				if err := json.Unmarshal([]byte(m.Payload), &msg); err != nil {
					continue
				}
				if msg.Origin == c.nodeID {
					continue // already delivered locally by the origin
				}
				h.handleBus(msg)
			}
		}
		_ = sub.Close()
	}
}

func (h *Hub) handleBus(msg busMessage) {
	switch msg.Kind {
	case "event":
		h.publishLocalAt(msg.AppID, msg.Channel, msg.Event, msg.Data, msg.Exclude, msg.Source, msg.Ts)
	case "disconnect_socket":
		h.disconnectSocketLocal(msg.Socket)
	case "terminate_user":
		h.terminateUserLocal(msg.AppID, msg.UserID)
	case "disconnect_app":
		h.disconnectAppLocal(msg.AppID)
	}
}

// --- membership transitions (atomic Lua) ---------------------------------

var subscribeScript = redis.NewScript(`
local now = tonumber(ARGV[1])
local expiry = tonumber(ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now)
local occupied = redis.call('ZCARD', KEYS[1]) == 0
redis.call('ZADD', KEYS[1], expiry, ARGV[3])
redis.call('HSET', KEYS[1] .. ':meta', 'app_id', ARGV[6], 'channel', ARGV[7], 'app', ARGV[8])
local first = 0
if ARGV[4] ~= '' then
  redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', now)
  if redis.call('ZCARD', KEYS[2]) == 0 then first = 1 end
  redis.call('ZADD', KEYS[2], expiry, ARGV[3])
  redis.call('HSET', KEYS[2] .. ':meta', 'app_id', ARGV[6], 'channel', ARGV[7], 'user_id', ARGV[4], 'app', ARGV[8])
  redis.call('HSET', KEYS[3], ARGV[4], ARGV[5])
end
return {occupied and 1 or 0, first}
`)

var unsubscribeScript = redis.NewScript(`
local now = tonumber(ARGV[1])
redis.call('ZREM', KEYS[1], ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now)
local vacated = redis.call('ZCARD', KEYS[1]) == 0
local app = redis.call('HGET', KEYS[1] .. ':meta', 'app') or ''
if vacated then redis.call('DEL', KEYS[1], KEYS[1] .. ':meta') end
local gone = 0
if ARGV[3] ~= '' then
  redis.call('ZREM', KEYS[2], ARGV[2])
  redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', now)
  if redis.call('ZCARD', KEYS[2]) == 0 then
    gone = 1
    redis.call('DEL', KEYS[2], KEYS[2] .. ':meta')
    redis.call('HDEL', KEYS[3], ARGV[3])
  end
end
return {vacated and 1 or 0, gone, app}
`)

var sweepChanScript = redis.NewScript(`
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', tonumber(ARGV[1]))
if redis.call('ZCARD', KEYS[1]) > 0 then return {0} end
local meta = redis.call('HMGET', KEYS[1] .. ':meta', 'app_id', 'channel', 'app')
redis.call('DEL', KEYS[1], KEYS[1] .. ':meta')
if not meta[1] then return {0} end
return {1, meta[1], meta[2], meta[3] or ''}
`)

var sweepPresScript = redis.NewScript(`
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', tonumber(ARGV[1]))
if redis.call('ZCARD', KEYS[1]) > 0 then return {0} end
local meta = redis.call('HMGET', KEYS[1] .. ':meta', 'app_id', 'channel', 'user_id', 'app')
redis.call('DEL', KEYS[1], KEYS[1] .. ':meta')
if not meta[1] then return {0} end
redis.call('HDEL', KEYS[2], meta[3])
return {1, meta[1], meta[2], meta[3], meta[4] or ''}
`)

func appJSON(app App) string {
	raw, _ := json.Marshal(app)
	return string(raw)
}

func parseAppJSON(raw string) (App, bool) {
	var app App
	if raw == "" || json.Unmarshal([]byte(raw), &app) != nil {
		return App{}, false
	}
	return app, true
}

// clusterSubscribe registers membership globally and reports the
// occupied / first-presence-user transitions. ok=false means Redis
// failed and the caller should fall back to local transitions.
func (h *Hub) clusterSubscribe(c *connection, sub *subscription, app App) (occupied, userFirst, ok bool) {
	if h.cluster == nil {
		return false, false, false
	}
	now := time.Now()
	info := string(sub.userInfo)
	if info == "" {
		info = "{}"
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	res, err := subscribeScript.Run(ctx, h.cluster.rdb,
		[]string{chanKey(c.appID, sub.channel), presKey(c.appID, sub.channel, sub.userID), membersKey(c.appID, sub.channel)},
		now.UnixMilli(), now.Add(memberTTL).UnixMilli(), c.socketID, sub.userID, info,
		c.appID, sub.channel, appJSON(app)).Int64Slice()
	if err != nil || len(res) != 2 {
		log.Printf("sockets: redis subscribe failed (degraded): %v", err)
		return false, false, false
	}
	h.registrySync(c)
	return res[0] == 1, res[1] == 1, true
}

func (h *Hub) clusterUnsubscribe(c *connection, sub *subscription) (vacated, userGone, ok bool) {
	if h.cluster == nil {
		return false, false, false
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	res, err := unsubscribeScript.Run(ctx, h.cluster.rdb,
		[]string{chanKey(c.appID, sub.channel), presKey(c.appID, sub.channel, sub.userID), membersKey(c.appID, sub.channel)},
		time.Now().UnixMilli(), c.socketID, sub.userID).Slice()
	if err != nil || len(res) != 3 {
		log.Printf("sockets: redis unsubscribe failed (degraded): %v", err)
		return false, false, false
	}
	h.registrySync(c)
	return res[0].(int64) == 1, res[1].(int64) == 1, true
}

// presenceMembers returns live global members userID -> user_info.
func (h *Hub) presenceMembers(appID, channel string) (map[string]json.RawMessage, bool) {
	if h.cluster == nil {
		return nil, false
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	now := time.Now().UnixMilli()
	keys, err := h.scanKeys(ctx, redisPrefix+"app:"+appID+":pres:"+enc(channel)+":*")
	if err != nil {
		return nil, false
	}
	live := map[string]bool{}
	for _, k := range keys {
		if strings.HasSuffix(k, ":meta") {
			continue
		}
		pipe := h.cluster.rdb.Pipeline()
		pipe.ZRemRangeByScore(ctx, k, "-inf", strconv.FormatInt(now, 10))
		card := pipe.ZCard(ctx, k)
		if _, err := pipe.Exec(ctx); err == nil && card.Val() > 0 {
			parts := strings.Split(k, ":")
			live[dec(parts[len(parts)-1])] = true
		}
	}
	infos, err := h.cluster.rdb.HGetAll(ctx, membersKey(appID, channel)).Result()
	if err != nil {
		return nil, false
	}
	out := map[string]json.RawMessage{}
	for userID := range live {
		info := infos[userID]
		if info == "" {
			info = "{}"
		}
		out[userID] = json.RawMessage(info)
	}
	return out, true
}

func (c *cluster) scanKeys(ctx context.Context, pattern string) ([]string, error) {
	var out []string
	iter := c.rdb.Scan(ctx, 0, pattern, 200).Iterator()
	for iter.Next(ctx) {
		out = append(out, iter.Val())
	}
	return out, iter.Err()
}

func (h *Hub) scanKeys(ctx context.Context, pattern string) ([]string, error) {
	return h.cluster.scanKeys(ctx, pattern)
}

// --- connection registry & node stats ------------------------------------

type registryEntry struct {
	Info   ConnectionInfo `json:"info"`
	NodeID string         `json:"node_id"`
}

func (h *Hub) registrySync(c *connection) {
	if h.cluster == nil {
		return
	}
	raw, err := json.Marshal(registryEntry{Info: c.info(), NodeID: h.cluster.nodeID})
	if err != nil {
		return
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	if err := h.cluster.rdb.Set(ctx, connKey(c.socketID), raw, memberTTL).Err(); err != nil && h.cluster.ctx.Err() == nil {
		log.Printf("sockets: redis registry sync failed (degraded): %v", err)
	}
}

func (h *Hub) registryDelete(socketID string) {
	if h.cluster == nil {
		return
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	_ = h.cluster.rdb.Del(ctx, connKey(socketID)).Err()
}

func (h *Hub) registryEntries() ([]registryEntry, bool) {
	if h.cluster == nil {
		return nil, false
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	keys, err := h.scanKeys(ctx, redisPrefix+"conn:*")
	if err != nil {
		return nil, false
	}
	if len(keys) == 0 {
		return []registryEntry{}, true
	}
	vals, err := h.cluster.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, false
	}
	out := make([]registryEntry, 0, len(vals))
	for _, v := range vals {
		s, _ := v.(string)
		var e registryEntry
		if s != "" && json.Unmarshal([]byte(s), &e) == nil {
			out = append(out, e)
		}
	}
	return out, true
}

type nodeStats struct {
	NodeID   string                     `json:"node_id"`
	Counters map[string]appCountersJSON `json:"counters"`
}
type appCountersJSON struct {
	In     int64 `json:"in"`
	Out    int64 `json:"out"`
	WhOK   int64 `json:"wh_ok"`
	WhFail int64 `json:"wh_fail"`
}

func (h *Hub) remoteCounters() map[string]appCountersJSON {
	out := map[string]appCountersJSON{}
	if h.cluster == nil {
		return out
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	keys, err := h.scanKeys(ctx, redisPrefix+"node:*")
	if err != nil {
		return out
	}
	if len(keys) == 0 {
		return out
	}
	vals, err := h.cluster.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return out
	}
	for _, v := range vals {
		s, _ := v.(string)
		var st nodeStats
		if s == "" || json.Unmarshal([]byte(s), &st) != nil || st.NodeID == h.cluster.nodeID {
			continue
		}
		for appID, c := range st.Counters {
			cur := out[appID]
			cur.In += c.In
			cur.Out += c.Out
			cur.WhOK += c.WhOK
			cur.WhFail += c.WhFail
			out[appID] = cur
		}
	}
	return out
}

// heartbeatLoop refreshes this node's registry/membership expiries and
// sweeps expired members left behind by dead nodes.
func (c *cluster) heartbeatLoop(h *Hub) {
	defer c.wg.Done()
	ticker := time.NewTicker(heartbeatEvery)
	defer ticker.Stop()
	h.heartbeat()
	for {
		select {
		case <-c.ctx.Done():
			// Best-effort deregistration on graceful shutdown.
			ctx, cancel := context.WithTimeout(context.Background(), redisOpTimeout)
			_ = c.rdb.Del(ctx, nodeKey(c.nodeID)).Err()
			cancel()
			return
		case <-ticker.C:
			h.heartbeat()
			h.sweep()
		}
	}
}

func (h *Hub) heartbeat() {
	c := h.cluster
	ctx, cancel := c.opCtx()
	defer cancel()
	expiry := time.Now().Add(memberTTL).UnixMilli()
	pipe := c.rdb.Pipeline()
	h.mu.RLock()
	conns := make([]*connection, 0, len(h.conns))
	for _, conn := range h.conns {
		conns = append(conns, conn)
	}
	counters := map[string]appCountersJSON{}
	for appID, ct := range h.counters {
		counters[appID] = appCountersJSON{In: ct.messagesIn, Out: ct.messagesOut, WhOK: ct.webhookSuccess, WhFail: ct.webhookFailed}
	}
	h.mu.RUnlock()
	for _, conn := range conns {
		raw, _ := json.Marshal(registryEntry{Info: conn.info(), NodeID: c.nodeID})
		pipe.Set(ctx, connKey(conn.socketID), raw, memberTTL)
		conn.mu.Lock()
		for _, sub := range conn.subs {
			pipe.ZAdd(ctx, chanKey(conn.appID, sub.channel), redis.Z{Score: float64(expiry), Member: conn.socketID})
			if sub.userID != "" {
				pipe.ZAdd(ctx, presKey(conn.appID, sub.channel, sub.userID), redis.Z{Score: float64(expiry), Member: conn.socketID})
			}
		}
		conn.mu.Unlock()
	}
	raw, _ := json.Marshal(nodeStats{NodeID: c.nodeID, Counters: counters})
	pipe.Set(ctx, nodeKey(c.nodeID), raw, 3*heartbeatEvery)
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("sockets: redis heartbeat failed (degraded): %v", err)
	}
}

// sweep prunes expired presence/channel membership. Lua transitions
// guarantee exactly one node emits member_removed / channel_vacated.
func (h *Hub) sweep() {
	c := h.cluster
	ctx, cancel := c.opCtx()
	defer cancel()
	now := time.Now().UnixMilli()

	if keys, err := h.scanKeys(ctx, redisPrefix+"app:*:pres:*"); err == nil {
		for _, k := range keys {
			if strings.HasSuffix(k, ":meta") {
				continue
			}
			parts := strings.Split(k, ":") // ponta-socket:app:{id}:pres:{chan}:{user}
			if len(parts) != 6 {
				continue
			}
			mk := membersKey(parts[2], dec(parts[4]))
			res, err := sweepPresScript.Run(ctx, c.rdb, []string{k, mk}, now).Slice()
			if err != nil || len(res) != 5 || res[0].(int64) != 1 {
				continue
			}
			appID, channel, userID := res[1].(string), res[2].(string), res[3].(string)
			h.Publish(appID, channel, "pusher_internal:member_removed",
				dataString(map[string]any{"user_id": userID}), "", "system")
			if app, ok := parseAppJSON(res[4].(string)); ok {
				h.emitWebhook(app, WebhookEvent{Name: WebhookMemberRemoved, Channel: channel, UserID: userID})
			}
		}
	}
	if keys, err := h.scanKeys(ctx, redisPrefix+"app:*:chan:*"); err == nil {
		for _, k := range keys {
			if strings.HasSuffix(k, ":meta") {
				continue
			}
			res, err := sweepChanScript.Run(ctx, c.rdb, []string{k}, now).Slice()
			if err != nil || len(res) != 4 || res[0].(int64) != 1 {
				continue
			}
			if app, ok := parseAppJSON(res[3].(string)); ok {
				h.emitWebhook(app, WebhookEvent{Name: WebhookChannelVacated, Channel: res[2].(string)})
			}
		}
	}
}

// globalChannels builds ChannelInfo from Redis membership.
func (h *Hub) globalChannels(appID, prefix string) ([]ChannelInfo, bool) {
	if h.cluster == nil {
		return nil, false
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	pattern := redisPrefix + "app:*:chan:*"
	if appID != "" {
		pattern = redisPrefix + "app:" + appID + ":chan:*"
	}
	keys, err := h.scanKeys(ctx, pattern)
	if err != nil {
		return nil, false
	}
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	out := []ChannelInfo{}
	for _, k := range keys {
		if strings.HasSuffix(k, ":meta") {
			continue
		}
		parts := strings.Split(k, ":")
		if len(parts) != 5 {
			continue
		}
		aid, channel := parts[2], dec(parts[4])
		if prefix != "" && !strings.HasPrefix(channel, prefix) {
			continue
		}
		pipe := h.cluster.rdb.Pipeline()
		pipe.ZRemRangeByScore(ctx, k, "-inf", now)
		card := pipe.ZCard(ctx, k)
		if _, err := pipe.Exec(ctx); err != nil || card.Val() == 0 {
			continue
		}
		info := ChannelInfo{AppID: aid, Name: channel, Type: channelType(channel), SubscriptionCount: int(card.Val())}
		if isPresenceChannel(channel) {
			if members, ok := h.presenceMembers(aid, channel); ok {
				for u := range members {
					info.Users = append(info.Users, u)
				}
				sort.Strings(info.Users)
				info.UserCount = len(info.Users)
			}
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AppID != out[j].AppID {
			return out[i].AppID < out[j].AppID
		}
		return out[i].Name < out[j].Name
	})
	return out, true
}

// --- cache channels in Redis ----------------------------------------------

func (h *Hub) redisStoreCache(appID, channel, event string, data json.RawMessage) bool {
	if h.cluster == nil {
		return false
	}
	ttl := h.cfg.CacheTTL
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	raw, _ := json.Marshal(map[string]any{"event": event, "data": data})
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	if err := h.cluster.rdb.Set(ctx, cacheKey(appID, channel), raw, ttl).Err(); err != nil {
		log.Printf("sockets: redis cache store failed (degraded): %v", err)
		return false
	}
	return true
}

func (h *Hub) redisCachedEvent(appID, channel string) (cachedEvent, bool, bool) {
	if h.cluster == nil {
		return cachedEvent{}, false, false
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	raw, err := h.cluster.rdb.Get(ctx, cacheKey(appID, channel)).Result()
	if err == redis.Nil {
		return cachedEvent{}, false, true
	}
	if err != nil {
		log.Printf("sockets: redis cache get failed (degraded): %v", err)
		return cachedEvent{}, false, false
	}
	var entry struct {
		Event string          `json:"event"`
		Data  json.RawMessage `json:"data"`
	}
	if json.Unmarshal([]byte(raw), &entry) != nil {
		return cachedEvent{}, false, true
	}
	return cachedEvent{event: entry.Event, data: entry.Data}, true, true
}

func (h *Hub) redisClearAppCache(appID string) {
	if h.cluster == nil {
		return
	}
	ctx, cancel := h.cluster.opCtx()
	defer cancel()
	keys, err := h.scanKeys(ctx, redisPrefix+"app:"+appID+":cache:*")
	if err == nil && len(keys) > 0 {
		_ = h.cluster.rdb.Del(ctx, keys...).Err()
	}
}

// --- webhook stream --------------------------------------------------------

type webhookStreamJob struct {
	App     App            `json:"app"`
	Payload string         `json:"payload"`
	Events  []WebhookEvent `json:"events"`
}

// enqueueWebhookStream returns false when Redis is unavailable so the
// caller can fall back to the in-process queue.
func (h *Hub) enqueueWebhookStream(job webhookJob) bool {
	if h.cluster == nil {
		return false
	}
	raw, err := json.Marshal(webhookStreamJob{App: job.app, Payload: string(job.payload), Events: job.events})
	if err != nil {
		return false
	}
	h.webhookWG.Add(1)
	go func() {
		defer h.webhookWG.Done()
		ctx, cancel := h.cluster.opCtx()
		defer cancel()
		if err := h.cluster.rdb.XAdd(ctx, &redis.XAddArgs{
			Stream: redisWebhookKey, Values: map[string]any{"job": string(raw)},
		}).Err(); err != nil && h.cluster.ctx.Err() == nil {
			log.Printf("sockets: redis webhook enqueue failed, delivering locally: %v", err)
			h.deliverWebhook(job.app, job.payload, job.events)
		}
	}()
	return true
}

func (c *cluster) webhookWorker(h *Hub) {
	defer c.wg.Done()
	// Create the consumer group (and stream) once; BUSYGROUP is fine.
	ctx, cancel := c.opCtx()
	_ = c.rdb.XGroupCreateMkStream(ctx, redisWebhookKey, redisWebhookGrp, "0").Err()
	cancel()
	lastClaim := time.Now()
	for c.ctx.Err() == nil {
		if time.Since(lastClaim) > 30*time.Second {
			lastClaim = time.Now()
			c.claimStaleWebhooks(h)
		}
		res, err := c.rdb.XReadGroup(c.ctx, &redis.XReadGroupArgs{
			Group: redisWebhookGrp, Consumer: c.nodeID,
			Streams: []string{redisWebhookKey, ">"}, Count: 10, Block: 5 * time.Second,
		}).Result()
		if err != nil {
			if err == redis.Nil || c.ctx.Err() != nil {
				continue
			}
			// Group may not exist yet if Redis was down at startup.
			ctx, cancel := c.opCtx()
			_ = c.rdb.XGroupCreateMkStream(ctx, redisWebhookKey, redisWebhookGrp, "0").Err()
			cancel()
			select {
			case <-c.ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			continue
		}
		for _, stream := range res {
			for _, msg := range stream.Messages {
				c.processWebhookMessage(h, msg)
			}
		}
	}
}

func (c *cluster) processWebhookMessage(h *Hub, msg redis.XMessage) {
	raw, _ := msg.Values["job"].(string)
	var job webhookStreamJob
	if json.Unmarshal([]byte(raw), &job) == nil {
		h.deliverWebhook(job.App, []byte(job.Payload), job.Events)
	} else {
		log.Printf("sockets: dropping malformed webhook stream job %s", msg.ID)
	}
	ctx, cancel := c.opCtx()
	defer cancel()
	pipe := c.rdb.Pipeline()
	pipe.XAck(ctx, redisWebhookKey, redisWebhookGrp, msg.ID)
	pipe.XDel(ctx, redisWebhookKey, msg.ID)
	_, _ = pipe.Exec(ctx)
}

func (c *cluster) claimStaleWebhooks(h *Hub) {
	ctx, cancel := c.opCtx()
	defer cancel()
	msgs, _, err := c.rdb.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream: redisWebhookKey, Group: redisWebhookGrp, Consumer: c.nodeID,
		MinIdle: webhookClaimIdle, Start: "0", Count: 10,
	}).Result()
	if err != nil {
		return
	}
	for _, msg := range msgs {
		c.processWebhookMessage(h, msg)
	}
}

// waitWebhookStream blocks until the stream is empty (all jobs acked
// and deleted) or the deadline passes. Test/shutdown helper.
func (h *Hub) waitWebhookStream() {
	if h.cluster == nil {
		return
	}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		ctx, cancel := h.cluster.opCtx()
		n, err := h.cluster.rdb.XLen(ctx, redisWebhookKey).Result()
		cancel()
		if err == nil && n == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

var _ = fmt.Sprintf
