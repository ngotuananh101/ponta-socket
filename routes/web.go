package routes

import (
	"net/http"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/alerts"
	"app/handlers/channels"
	"app/handlers/connections"
	"app/handlers/dashboard"
	"app/handlers/debugconsole"
	"app/handlers/guard"
	"app/handlers/metrics"
	"app/handlers/sessions"
	"app/handlers/socketapps"
	"app/handlers/users"
	"app/handlers/webhooks"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Middleware(auth.RedirectIfAuthenticated{}).Group(func(route *routing.Router) {
		route.Get("/login", sessions.Create).Name("login")
		route.Post("/login", sessions.Store)
	})

	route.Middleware(auth.Authenticate{}).Group(func(route *routing.Router) {
		// Read-only pages: admins and viewers alike.
		route.Get("/", dashboard.Index).Name("dashboard")
		route.Post("/logout", sessions.Destroy).Name("logout")
		route.Get("/apps", socketapps.Index).Name("apps.index")
		route.Get("/connections", connections.Index).Name("connections.index")
		route.Get("/channels", channels.Index).Name("channels.index")
		route.Get("/webhooks", webhooks.Index).Name("webhooks.index")
		route.Get("/metrics/history", metrics.Index).Name("metrics.index")
		route.Get("/alerts", alerts.Index).Name("alerts.index")
		route.Get("/debug", debugconsole.Index).Name("debug.index")

		// Every mutation is admin-only; viewers get a clear 403 from
		// the guard even when calling the routes directly.
		route.Middleware(guard.RequireAdmin{}).Group(func(route *routing.Router) {
			route.Post("/apps", socketapps.Store).Name("apps.store")
			route.Put("/apps/{socket_app}", socketapps.Update).Name("apps.update")
			route.Delete("/apps/{socket_app}", socketapps.Destroy).Name("apps.destroy")
			route.Post("/apps/{socket_app}/rotate-secret", socketapps.RotateSecret).Name("apps.rotate-secret")

			route.Delete("/connections/{socket_id}", connections.Destroy).Name("connections.destroy")

			route.Post("/webhooks/{webhook_delivery}/retry", webhooks.Retry).Name("webhooks.retry")

			route.Post("/debug/publish", debugconsole.Store).Name("debug.publish")

			route.Post("/alerts", alerts.Store).Name("alerts.store")
			route.Put("/alerts/{alert_rule}", alerts.Update).Name("alerts.update")
			route.Post("/alerts/{alert_rule}/toggle", alerts.Toggle).Name("alerts.toggle")
			route.Delete("/alerts/{alert_rule}", alerts.Destroy).Name("alerts.destroy")

			route.Get("/users", users.Index).Name("users.index")
			route.Post("/users", users.Store).Name("users.store")
			route.Put("/users/{user}", users.Update).Name("users.update")
			route.Post("/users/{user}/reset-password", users.ResetPassword).Name("users.reset-password")
			route.Delete("/users/{user}", users.Destroy).Name("users.destroy")
		})
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
