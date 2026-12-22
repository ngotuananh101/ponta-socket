package channels

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/services"
)

func Index(r *web.Request) *web.Response {
	return inertia.Render("Channels/Index", inertia.Props{
		"channels": services.From(r).Hub.Channels("", ""),
	})
}
