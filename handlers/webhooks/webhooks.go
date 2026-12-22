package webhooks

import (
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// Index lists the most recent webhook deliveries across apps.
func Index(r *web.Request) *web.Response {
	deliveries, err := model.Query[models.WebhookDelivery]().
		OrderByDesc("id").Limit(100).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	apps, err := model.Query[models.SocketApp]().OrderBy("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Webhooks/Index", inertia.Props{
		"deliveries": deliveries,
		"apps":       apps,
	})
}

// Retry re-sends one stored delivery payload to the app's current
// webhook URL and updates its row.
func Retry(r *web.Request) *web.Response {
	delivery, err := model.FromRoute[models.WebhookDelivery](r)
	if err != nil {
		return web.Fail(err)
	}
	if err := services.From(r).RetryWebhookDelivery(r, delivery.ID); err != nil {
		inertia.Flash(r, "status", "Retry failed: "+err.Error())
		return web.RedirectRoute("webhooks.index")
	}
	models.RecordAudit(r, "webhook.retried", delivery.AppID)
	inertia.Flash(r, "status", "Delivery retried.")
	return web.RedirectRoute("webhooks.index")
}
