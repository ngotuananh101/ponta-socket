package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestGuestsAreRedirectedToLogin(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertRedirectToRoute("login")
	client.Get("/apps").AssertRedirectToRoute("login")
	client.Get("/login").AssertOK().AssertInertia("Auth/Login")
}

func TestAdminCanViewDashboardAndManageApps(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User)

	client.ActingAs(&admin).Get("/").AssertOK().AssertInertia("Dashboard")
	client.ActingAs(&admin).Get("/apps").AssertOK().AssertInertia("Apps/Index")
	client.ActingAs(&admin).Get("/connections").AssertOK().AssertInertia("Connections/Index")
	client.ActingAs(&admin).Get("/channels").AssertOK().AssertInertia("Channels/Index")
	client.ActingAs(&admin).Get("/debug").AssertOK().AssertInertia("Debug/Index")

	// Create an app; credentials are generated server-side.
	client.ActingAs(&admin).Post("/apps", url.Values{
		"name":                        {"Chat"},
		"allowed_origins":             {"example.com"},
		"enabled":                     {"true"},
		"max_connections":             {"0"},
		"max_channels_per_connection": {"100"},
		"max_message_size":            {"10240"},
	}).AssertRedirectToRoute("apps.index")

	client.AssertDatabaseHas("socket_apps", db.Values{"name": "Chat", "enabled": true})

	app, err := model.Query[models.SocketApp]().WhereEq("name", "Chat").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if app.AppID == "" || app.Key == "" || app.Secret == "" {
		t.Fatalf("credentials not generated: %+v", app)
	}
	if len(app.AllowedOrigins.V) != 1 || app.AllowedOrigins.V[0] != "example.com" {
		t.Fatalf("origins = %v", app.AllowedOrigins.V)
	}

	// Rotate secret changes it.
	oldSecret := app.Secret
	client.ActingAs(&admin).Post("/apps/"+itoa(app.ID)+"/rotate-secret", url.Values{}).
		AssertRedirectToRoute("apps.index")
	client.Refresh(&app)
	if app.Secret == oldSecret {
		t.Fatal("secret was not rotated")
	}

	// Disable via update, then delete.
	client.ActingAs(&admin).Put("/apps/"+itoa(app.ID), url.Values{
		"name":                        {"Chat"},
		"allowed_origins":             {"*"},
		"enabled":                     {"false"},
		"max_connections":             {"10"},
		"max_channels_per_connection": {"50"},
		"max_message_size":            {"2048"},
	}).AssertRedirectToRoute("apps.index")
	client.Refresh(&app)
	if app.Enabled || app.MaxConnections != 10 {
		t.Fatalf("update not applied: %+v", app)
	}

	client.ActingAs(&admin).Delete("/apps/" + itoa(app.ID)).AssertRedirectToRoute("apps.index")
	client.AssertDatabaseMissing("socket_apps", db.Values{"id": app.ID})
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }
