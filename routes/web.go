package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/channels"
	"app/handlers/connections"
	"app/handlers/dashboard"
	"app/handlers/debugconsole"
	"app/handlers/sessions"
	"app/handlers/socketapps"
	"app/handlers/webhooks"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		route.Get("/", dashboard.Index).Name("dashboard")
		route.Post("/logout", sessions.Destroy).Name("logout")

		route.Get("/apps", socketapps.Index).Name("apps.index")
		route.Post("/apps", socketapps.Store).Name("apps.store")
		route.Put("/apps/{socket_app}", socketapps.Update).Name("apps.update")
		route.Delete("/apps/{socket_app}", socketapps.Destroy).Name("apps.destroy")
		route.Post("/apps/{socket_app}/rotate-secret", socketapps.RotateSecret).Name("apps.rotate-secret")

		route.Get("/connections", connections.Index).Name("connections.index")
		route.Delete("/connections/{socket_id}", connections.Destroy).Name("connections.destroy")

		route.Get("/channels", channels.Index).Name("channels.index")

		route.Get("/webhooks", webhooks.Index).Name("webhooks.index")
		route.Post("/webhooks/{webhook_delivery}/retry", webhooks.Retry).Name("webhooks.retry")

		route.Get("/debug", debugconsole.Index).Name("debug.index")
		route.Post("/debug/publish", debugconsole.Store).Name("debug.publish")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
