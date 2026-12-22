package services

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/sockets"
)

// webhookDeliveryRetention caps stored deliveries per app; older rows
// are pruned after each insert.
const webhookDeliveryRetention = 500

// webhookRecorder persists hub webhook deliveries. It carries an
// application context captured at startup because deliveries finish on
// background goroutines, outside any request.
type webhookRecorder struct {
	ctx context.Context
}

func (r webhookRecorder) RecordWebhook(_ context.Context, d sockets.WebhookDelivery) error {
	names := make([]string, 0, len(d.Events))
	for _, e := range d.Events {
		names = append(names, e.Name)
	}
	delivery := models.WebhookDelivery{
		AppID:      d.AppID,
		AppName:    d.AppName,
		URL:        d.URL,
		Events:     db.NewJSON(names),
		Payload:    string(d.Payload),
		Status:     d.Status,
		HTTPStatus: int64(d.HTTPStatus),
		Attempts:   int64(d.Attempts),
		Error:      d.Error,
	}
	if app, err := model.Query[models.SocketApp]().WhereEq("app_id", d.AppID).First(r.ctx); err == nil {
		delivery.SocketAppID = &app.ID
	}
	if err := model.Create(r.ctx, &delivery); err != nil {
		return err
	}
	r.prune(d.AppID)
	return nil
}

func (r webhookRecorder) prune(appID string) {
	old, err := model.Query[models.WebhookDelivery]().
		WhereEq("app_id", appID).
		OrderByDesc("id").
		Offset(webhookDeliveryRetention).
		Limit(100).
		Get(r.ctx)
	if err != nil {
		return
	}
	for i := range old {
		_ = model.Delete(r.ctx, &old[i])
	}
}

// RetryWebhookDelivery re-sends a stored payload to the app's current
// webhook URL, signed with its current secret, and updates the row
// (attempts accumulate). The payload's time_ms stays the original.
func (s *Services) RetryWebhookDelivery(ctx context.Context, id int64) error {
	delivery, err := model.Query[models.WebhookDelivery]().WhereEq("id", id).First(ctx)
	if err != nil {
		return err
	}
	app, err := model.Query[models.SocketApp]().WhereEq("app_id", delivery.AppID).First(ctx)
	if err != nil {
		return fmt.Errorf("app no longer exists")
	}
	if !app.Enabled {
		return fmt.Errorf("app is disabled")
	}
	if app.WebhookURL == "" {
		return fmt.Errorf("app has no webhook URL configured")
	}
	status, attempts, sendErr := sockets.SendWebhook(ctx,
		&http.Client{Timeout: 5 * time.Second},
		sockets.App{ID: app.AppID, Key: app.Key, Secret: app.Secret, WebhookURL: app.WebhookURL},
		[]byte(delivery.Payload), 3, 500*time.Millisecond)

	values := db.Values{
		"url":         app.WebhookURL,
		"http_status": int64(status),
		"attempts":    delivery.Attempts + int64(attempts),
		"status":      "success",
		"error":       "",
	}
	if sendErr != nil {
		values["status"] = "failed"
		values["error"] = sendErr.Error()
	}
	if err := model.Update(ctx, &delivery, values); err != nil {
		return err
	}
	s.Hub.RecordWebhookResult(app.AppID, sendErr == nil)
	return nil
}
