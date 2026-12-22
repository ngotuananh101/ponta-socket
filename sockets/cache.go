package sockets

import (
	"encoding/json"
	"strings"
	"time"
)

// Cache channels (Pusher): cache-, private-cache- and presence-cache-
// prefixed channels remember the last server-triggered event for
// CacheTTL (default 30 minutes) and replay it to new subscribers.
// There is no per-app toggle; the prefix is the opt-in, as in Soketi.

func isCacheChannel(name string) bool {
	return strings.HasPrefix(name, "cache-") ||
		strings.HasPrefix(name, "private-cache-") ||
		strings.HasPrefix(name, "presence-cache-")
}

func isPrivateChannel(name string) bool {
	return strings.HasPrefix(name, "private-")
}

func isPresenceChannel(name string) bool {
	return strings.HasPrefix(name, "presence-")
}

type cachedEvent struct {
	event     string
	data      json.RawMessage
	expiresAt time.Time
}

// storeCache remembers a REST-triggered event for a cache channel.
// Client events and dashboard publishes never reach here (Publish only
// stores source == "rest").
func (h *Hub) storeCache(appID, channel, event string, data json.RawMessage) {
	if h.redisStoreCache(appID, channel, event, data) {
		return
	}
	ttl := h.cfg.CacheTTL
	if ttl <= 0 {
		ttl = 30 * time.Minute
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cache[appID] == nil {
		h.cache[appID] = make(map[string]cachedEvent)
	}
	h.cache[appID][channel] = cachedEvent{
		event:     event,
		data:      append(json.RawMessage(nil), data...),
		expiresAt: h.now().Add(ttl),
	}
}

// cachedEventFor returns the unexpired cached event, deleting (and
// missing on) an expired entry.
func (h *Hub) cachedEventFor(appID, channel string) (cachedEvent, bool) {
	if entry, found, ok := h.redisCachedEvent(appID, channel); ok {
		return entry, found
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, ok := h.cache[appID][channel]
	if !ok {
		return cachedEvent{}, false
	}
	if !h.now().Before(entry.expiresAt) {
		delete(h.cache[appID], channel)
		return cachedEvent{}, false
	}
	return entry, true
}

// clearAppCache drops every cached event of an app (disable/delete).
func (h *Hub) clearAppCache(appID string) {
	h.redisClearAppCache(appID)
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.cache, appID)
}

// deliverCached runs right after subscription_succeeded on a cache
// channel: replay the cached event, or report a cache miss to the
// subscriber and via webhook.
func (c *connection) deliverCached(app App, channel string) {
	if entry, ok := c.hub.cachedEventFor(c.appID, channel); ok {
		c.sendEvent(entry.event, channel, entry.data)
		return
	}
	c.sendEvent("pusher:cache_miss", channel, dataString(map[string]any{}))
	c.hub.emitWebhook(app, WebhookEvent{Name: WebhookCacheMiss, Channel: channel})
}
