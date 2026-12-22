package sockets

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Pusher-compatible REST API:
//
//	POST /apps/{app_id}/events
//	POST /apps/{app_id}/batch_events
//	GET  /apps/{app_id}/channels
//	GET  /apps/{app_id}/channels/{channel}
//	GET  /apps/{app_id}/channels/{channel}/users
//	POST /apps/{app_id}/users/{user_id}/terminate_connections
//
// All requests are authenticated with Pusher's signed-query scheme.
func (s *Hub) handleREST(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/apps/")
	parts := strings.Split(rest, "/")
	if len(parts) < 2 || parts[0] == "" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	appID := parts[0]
	app, ok := s.lookup.ByID(r.Context(), appID)
	if !ok {
		http.Error(w, "unknown app", http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	if err := verifyRESTAuth(app, r, body); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	if !app.Enabled {
		http.Error(w, "app disabled", http.StatusForbidden)
		return
	}

	switch {
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "events":
		s.restTrigger(w, appID, body)
	case r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "batch_events":
		s.restBatch(w, appID, body)
	case r.Method == http.MethodGet && len(parts) == 2 && parts[1] == "channels":
		s.restChannels(w, r, appID)
	case r.Method == http.MethodGet && len(parts) == 3 && parts[1] == "channels":
		channel, _ := url.PathUnescape(parts[2])
		s.restChannel(w, r, appID, channel)
	case r.Method == http.MethodGet && len(parts) == 4 && parts[1] == "channels" && parts[3] == "users":
		channel, _ := url.PathUnescape(parts[2])
		s.restChannelUsers(w, appID, channel)
	case r.Method == http.MethodPost && len(parts) == 4 && parts[1] == "users" && parts[3] == "terminate_connections":
		userID, _ := url.PathUnescape(parts[2])
		s.TerminateUser(appID, userID)
		writeJSON(w, http.StatusOK, map[string]any{})
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

type triggerRequest struct {
	Name     string          `json:"name"`
	Channel  string          `json:"channel"`
	Channels []string        `json:"channels"`
	Data     json.RawMessage `json:"data"`
	SocketID string          `json:"socket_id"`
	Info     string          `json:"info"`
}

func (t triggerRequest) channelList() []string {
	if len(t.Channels) > 0 {
		return t.Channels
	}
	if t.Channel != "" {
		return []string{t.Channel}
	}
	return nil
}

func (s *Hub) restTrigger(w http.ResponseWriter, appID string, body []byte) {
	var req triggerRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Name == "" || len(req.channelList()) == 0 {
		http.Error(w, "name and channel(s) required", http.StatusBadRequest)
		return
	}
	if len(req.channelList()) > 100 {
		http.Error(w, "too many channels", http.StatusBadRequest)
		return
	}
	data := NormalizeData(req.Data)
	for _, channel := range req.channelList() {
		s.Publish(appID, channel, req.Name, data, req.SocketID, "rest")
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (s *Hub) restBatch(w http.ResponseWriter, appID string, body []byte) {
	var req struct {
		Batch []triggerRequest `json:"batch"`
	}
	if err := json.Unmarshal(body, &req); err != nil || len(req.Batch) == 0 {
		http.Error(w, "batch required", http.StatusBadRequest)
		return
	}
	if len(req.Batch) > 10 {
		http.Error(w, "batch too large (max 10)", http.StatusBadRequest)
		return
	}
	for _, item := range req.Batch {
		data := NormalizeData(item.Data)
		for _, channel := range item.channelList() {
			s.Publish(appID, channel, item.Name, data, item.SocketID, "rest")
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (s *Hub) restChannels(w http.ResponseWriter, r *http.Request, appID string) {
	prefix := r.URL.Query().Get("filter_by_prefix")
	info := r.URL.Query().Get("info")
	channels := map[string]any{}
	for _, ch := range s.Channels(appID, prefix) {
		entry := map[string]any{}
		if strings.Contains(info, "user_count") && isPresenceChannel(ch.Name) {
			entry["user_count"] = ch.UserCount
		}
		if strings.Contains(info, "subscription_count") {
			entry["subscription_count"] = ch.SubscriptionCount
		}
		channels[ch.Name] = entry
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": channels})
}

func (s *Hub) restChannel(w http.ResponseWriter, r *http.Request, appID, channel string) {
	info := r.URL.Query().Get("info")
	for _, ch := range s.Channels(appID, "") {
		if ch.Name == channel {
			resp := map[string]any{"occupied": true}
			if strings.Contains(info, "user_count") && isPresenceChannel(ch.Name) {
				resp["user_count"] = ch.UserCount
			}
			if strings.Contains(info, "subscription_count") {
				resp["subscription_count"] = ch.SubscriptionCount
			}
			writeJSON(w, http.StatusOK, resp)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"occupied": false})
}

func (s *Hub) restChannelUsers(w http.ResponseWriter, appID, channel string) {
	users := []map[string]string{}
	for _, ch := range s.Channels(appID, "") {
		if ch.Name == channel {
			for _, id := range ch.Users {
				users = append(users, map[string]string{"id": id})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}
