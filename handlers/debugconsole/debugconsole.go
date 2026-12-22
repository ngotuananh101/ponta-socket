package debugconsole

import (
	"encoding/json"

	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
	"app/sockets"
)

func Index(r *web.Request) *web.Response {
	apps, err := model.Query[models.SocketApp]().OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	hub := services.From(r).Hub
	return inertia.Render("Debug/Index", inertia.Props{
		"apps":   apps,
		"events": hub.RecentEvents("", 100),
	})
}

type PublishForm struct {
	AppID   string `json:"app_id"`
	Channel string `json:"channel"`
	Event   string `json:"event"`
	Data    string `json:"data"` // JSON text
}

func (f *PublishForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.AppID, rule.Required),
		rule.Field(&f.Channel, rule.Required, rule.Max(200)),
		rule.Field(&f.Event, rule.Required, rule.Max(200)),
	)
}

// Store publishes a test event through the hub, as the REST API would.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[PublishForm]()
	if err != nil {
		return web.Fail(err)
	}
	data := json.RawMessage(form.Data)
	if len(data) == 0 || !json.Valid(data) {
		return web.Invalid("data", "Data must be valid JSON.")
	}
	delivered := services.From(r).Hub.Publish(
		form.AppID, form.Channel, form.Event, sockets.NormalizeData(data), "", "dashboard",
	)
	models.RecordAudit(r, "debug.published", form.AppID+" "+form.Channel+" "+form.Event)
	inertia.Flash(r, "status", delivered)
	return web.RedirectRoute("debug.index")
}
