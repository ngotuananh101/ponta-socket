package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/services"
)

// Sockets mounts the Pusher-compatible endpoints as standard handlers on
// Bare routes. They need the request body unread (signed REST API) and,
// for WebSockets, no route timeout — hence Timeout(0) on the socket
// route and route.Handle instead of Laravel handlers.
//
// The hub is resolved per request from services so it is the same
// instance the dashboard reads live state from.
func Sockets(route *routing.Router, cfg *config.Config) {
	route.Timeout(0).Handle("/app/{key}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		services.From(r.Context()).Hub.WebSocketHandler().ServeHTTP(w, r)
	}))
	route.Handle("/apps/{app_id}/{rest...}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		services.From(r.Context()).Hub.RESTHandler().ServeHTTP(w, r)
	}))
	route.Handle("/metrics", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		services.From(r.Context()).Hub.MetricsHandler().ServeHTTP(w, r)
	}))
}
