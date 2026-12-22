package socketapps

import (
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/handlers/dashboard"
	"app/models"
	"app/services"
	"app/sockets"
)

type AppForm struct {
	Name                     string   `json:"name"`
	AllowedOrigins           string   `json:"allowed_origins"` // comma or newline separated
	Enabled                  bool     `json:"enabled"`
	MaxConnections           int64    `json:"max_connections"`
	MaxChannelsPerConnection int64    `json:"max_channels_per_connection"`
	MaxMessageSize           int64    `json:"max_message_size"`
	WebhookURL               string   `json:"webhook_url"`
	WebhookEvents            []string `json:"webhook_events"`
}

func (f *AppForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.MaxConnections, rule.Min(0)),
		rule.Field(&f.MaxChannelsPerConnection, rule.Min(1)),
		rule.Field(&f.MaxMessageSize, rule.Min(256)),
	)
}

// cleanWebhook validates the webhook URL (empty disables webhooks)
// and keeps only known event names, in canonical order.
func (f *AppForm) cleanWebhook() (events []string, ok bool) {
	f.WebhookURL = strings.TrimSpace(f.WebhookURL)
	if f.WebhookURL != "" && !sockets.ValidateWebhookURL(f.WebhookURL) {
		return nil, false
	}
	events = []string{}
	for _, name := range sockets.WebhookEventNames {
		for _, chosen := range f.WebhookEvents {
			if chosen == name {
				events = append(events, name)
			}
		}
	}
	return events, true
}

func parseOrigins(raw string) []string {
	origins := []string{}
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' }) {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}

func Index(r *web.Request) *web.Response {
	stats, err := dashboard.AppStats(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Apps/Index", inertia.Props{"apps": stats})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[AppForm]()
	if err != nil {
		return web.Fail(err)
	}
	webhookEvents, ok := form.cleanWebhook()
	if !ok {
		return web.Invalid("webhook_url", "Webhook URL must be a valid http(s) URL.")
	}
	app := models.NewSocketApp(form.Name, parseOrigins(form.AllowedOrigins))
	app.WebhookURL = form.WebhookURL
	app.WebhookEvents = db.NewJSON(webhookEvents)
	app.Enabled = form.Enabled
	app.MaxConnections = form.MaxConnections
	if form.MaxChannelsPerConnection > 0 {
		app.MaxChannelsPerConnection = form.MaxChannelsPerConnection
	}
	if form.MaxMessageSize > 0 {
		app.MaxMessageSize = form.MaxMessageSize
	}
	if err := model.Create(r, &app); err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "app.created", app.AppID+" ("+app.Name+")")
	// The secret is shown exactly once, via flash.
	inertia.Flash(r, "createdApp", map[string]any{
		"name": app.Name, "app_id": app.AppID, "key": app.Key, "secret": app.Secret,
	})
	return web.RedirectRoute("apps.index")
}

func Update(r *web.Request) *web.Response {
	app, err := model.FromRoute[models.SocketApp](r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[AppForm]()
	if err != nil {
		return web.Fail(err)
	}
	webhookEvents, ok := form.cleanWebhook()
	if !ok {
		return web.Invalid("webhook_url", "Webhook URL must be a valid http(s) URL.")
	}
	wasEnabled := app.Enabled
	err = model.Update(r, &app, db.Values{
		"name":                        form.Name,
		"allowed_origins":             db.NewJSON(parseOrigins(form.AllowedOrigins)),
		"enabled":                     form.Enabled,
		"max_connections":             form.MaxConnections,
		"max_channels_per_connection": form.MaxChannelsPerConnection,
		"max_message_size":            form.MaxMessageSize,
		"webhook_url":                 form.WebhookURL,
		"webhook_events":              db.NewJSON(webhookEvents),
	})
	if err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "app.updated", app.AppID+" ("+app.Name+")")
	if wasEnabled && !form.Enabled {
		services.From(r).Hub.DisconnectApp(app.AppID)
	}
	return web.RedirectRoute("apps.index")
}

// RotateSecret replaces the app secret; the new one is flashed once.
// Existing connections stay up, but new subscribes/REST calls must use
// the new secret immediately.
func RotateSecret(r *web.Request) *web.Response {
	app, err := model.FromRoute[models.SocketApp](r)
	if err != nil {
		return web.Fail(err)
	}
	secret := models.RandomHex(32)
	if err := model.Update(r, &app, db.Values{"secret": secret}); err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "app.secret_rotated", app.AppID+" ("+app.Name+")")
	inertia.Flash(r, "createdApp", map[string]any{
		"name": app.Name, "app_id": app.AppID, "key": app.Key, "secret": secret,
	})
	return web.RedirectRoute("apps.index")
}

func Destroy(r *web.Request) *web.Response {
	app, err := model.FromRoute[models.SocketApp](r)
	if err != nil {
		return web.Fail(err)
	}
	services.From(r).Hub.DisconnectApp(app.AppID)
	if err := model.Delete(r, &app); err != nil {
		return web.Fail(err)
	}
	models.RecordAudit(r, "app.deleted", app.AppID+" ("+app.Name+")")
	return web.RedirectRoute("apps.index")
}
