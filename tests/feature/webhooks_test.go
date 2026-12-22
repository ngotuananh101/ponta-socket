package feature_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAdminCanConfigureWebhooksAndRetryDeliveries(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User)

	var received atomic.Int64
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received.Add(1)
		if r.Header.Get("X-Pusher-Key") == "" || r.Header.Get("X-Pusher-Signature") == "" {
			t.Errorf("missing webhook signature headers")
		}
		io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	// Create an app with webhook config through the dashboard form.
	client.ActingAs(&admin).PostJSON("/apps", map[string]any{
		"name": "Hooked", "allowed_origins": "*", "enabled": true,
		"max_connections": 0, "max_channels_per_connection": 100, "max_message_size": 10240,
		"webhook_url":    receiver.URL,
		"webhook_events": []string{"channel_occupied", "cache_miss", "bogus_event"},
	}).AssertRedirectToRoute("apps.index")

	app, err := model.Query[models.SocketApp]().WhereEq("name", "Hooked").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if app.WebhookURL != receiver.URL {
		t.Fatalf("webhook_url = %q", app.WebhookURL)
	}
	// Unknown event names are dropped, known ones kept in order.
	if got := strings.Join(app.WebhookEvents.V, ","); got != "channel_occupied,cache_miss" {
		t.Fatalf("webhook_events = %v", app.WebhookEvents.V)
	}

	// A non-http(s) webhook URL is rejected and nothing is created.
	client.ActingAs(&admin).Post("/apps", url.Values{
		"name": {"Bad"}, "allowed_origins": {"*"}, "enabled": {"true"},
		"max_connections": {"0"}, "max_channels_per_connection": {"100"}, "max_message_size": {"10240"},
		"webhook_url": {"ftp://example.com/hook"},
	})
	client.AssertDatabaseMissing("socket_apps", db.Values{"name": "Bad"})

	// A failed delivery shows on the Webhooks page and can be retried.
	delivery := models.WebhookDelivery{
		SocketAppID: &app.ID, AppID: app.AppID, AppName: app.Name,
		URL: receiver.URL, Events: db.NewJSON([]string{"channel_occupied"}),
		Payload: `{"time_ms":1,"events":[{"name":"channel_occupied","channel":"public-news"}]}`,
		Status:  "failed", HTTPStatus: 500, Attempts: 3, Error: "webhook endpoint returned HTTP 500",
	}
	if err := model.Create(client.Context(), &delivery); err != nil {
		t.Fatal(err)
	}

	client.ActingAs(&admin).Get("/webhooks").AssertOK().AssertInertia("Webhooks/Index")
	client.ActingAs(&admin).Post("/webhooks/"+itoa(delivery.ID)+"/retry", url.Values{}).
		AssertRedirectToRoute("webhooks.index")

	client.Refresh(&delivery)
	if delivery.Status != "success" || delivery.HTTPStatus != 200 || delivery.Attempts != 4 || delivery.Error != "" {
		t.Fatalf("delivery after retry = %+v", delivery)
	}
	if received.Load() != 1 {
		t.Fatalf("receiver got %d requests, want 1", received.Load())
	}
}
