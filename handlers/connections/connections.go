package connections

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

func Index(r *web.Request) *web.Response {
	return inertia.Render("Connections/Index", inertia.Props{
		"connections": services.From(r).Hub.Connections(""),
	})
}

// Destroy disconnects one live socket by its socket id.
func Destroy(r *web.Request) *web.Response {
	socketID := r.PathValue("socket_id")
	if services.From(r).Hub.DisconnectSocket(socketID) {
		models.RecordAudit(r, "connection.disconnected", socketID)
	}
	return web.RedirectRoute("connections.index")
}
