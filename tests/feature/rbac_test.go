package feature_test

import (
	"net/url"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func appForm(name string) url.Values {
	return url.Values{
		"name": {name}, "allowed_origins": {"*"}, "enabled": {"true"},
		"max_connections": {"0"}, "max_channels_per_connection": {"100"},
		"max_message_size": {"10240"},
	}
}

// Viewers can read every monitoring page but every mutation route is
// blocked by the backend guard with 403, group by group.
func TestViewerIsReadOnlyEverywhere(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User)
	viewer := client.Create(factories.User.State(factories.Viewer))

	app := models.NewSocketApp("Chat", []string{"*"})
	if err := model.Create(client.Context(), &app); err != nil {
		t.Fatal(err)
	}
	delivery := models.WebhookDelivery{
		SocketAppID: &app.ID, AppID: app.AppID, AppName: app.Name,
		URL: "http://127.0.0.1:1/hook", Events: db.NewJSON([]string{"channel_occupied"}),
		Payload: `{"time_ms":1,"events":[]}`, Status: "failed", Attempts: 1,
	}
	if err := model.Create(client.Context(), &delivery); err != nil {
		t.Fatal(err)
	}
	oldSecret := app.Secret

	// Reads are allowed.
	for _, path := range []string{"/", "/apps", "/connections", "/channels", "/webhooks", "/debug"} {
		client.ActingAs(&viewer).Get(path).AssertOK()
	}

	// Apps: create / update (incl. disable) / rotate / delete blocked.
	client.ActingAs(&viewer).Post("/apps", appForm("Nope")).AssertForbidden()
	disable := appForm("Chat")
	disable.Set("enabled", "false")
	client.ActingAs(&viewer).Put("/apps/"+itoa(app.ID), disable).AssertForbidden()
	client.ActingAs(&viewer).Post("/apps/"+itoa(app.ID)+"/rotate-secret", url.Values{}).AssertForbidden()
	client.ActingAs(&viewer).Delete("/apps/" + itoa(app.ID)).AssertForbidden()

	// Connections, webhooks, debug publish blocked.
	client.ActingAs(&viewer).Delete("/connections/123.456").AssertForbidden()
	client.ActingAs(&viewer).Post("/webhooks/"+itoa(delivery.ID)+"/retry", url.Values{}).AssertForbidden()
	client.ActingAs(&viewer).Post("/debug/publish", url.Values{
		"app_id": {app.AppID}, "channel": {"public-test"},
		"event": {"test-event"}, "data": {`{"message":"hi"}`},
	}).AssertForbidden()

	// User management is entirely admin-only, reads included.
	client.ActingAs(&viewer).Get("/users").AssertForbidden()
	client.ActingAs(&viewer).Post("/users", url.Values{
		"name": {"Eve"}, "email": {"eve@example.com"},
		"password": {"password123"}, "role": {"admin"},
	}).AssertForbidden()
	client.ActingAs(&viewer).Put("/users/"+itoa(viewer.ID), url.Values{
		"name": {"Viewer"}, "role": {"admin"},
	}).AssertForbidden()
	client.ActingAs(&viewer).Post("/users/"+itoa(admin.ID)+"/reset-password", url.Values{
		"password": {"password123"},
	}).AssertForbidden()
	client.ActingAs(&viewer).Delete("/users/" + itoa(admin.ID)).AssertForbidden()

	// Nothing changed.
	client.AssertDatabaseMissing("socket_apps", db.Values{"name": "Nope"})
	client.AssertDatabaseMissing("users", db.Values{"email": "eve@example.com"})
	client.Refresh(&app)
	if !app.Enabled || app.Secret != oldSecret {
		t.Fatalf("app mutated by viewer: %+v", app)
	}
	client.Refresh(&viewer)
	if viewer.Role != models.RoleViewer {
		t.Fatalf("viewer promoted themselves: %s", viewer.Role)
	}
	client.Refresh(&delivery)
	if delivery.Attempts != 1 {
		t.Fatalf("delivery retried by viewer: %+v", delivery)
	}
	// Denied attempts are audited with the viewer as actor.
	client.AssertDatabaseHas("audit_logs", db.Values{
		"user_id": viewer.ID, "action": "auth.denied",
	})
}

func TestAdminManagesUsers(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User)

	client.ActingAs(&admin).Get("/users").AssertOK().AssertInertia("Users/Index")

	// Create a viewer (email is normalized to lowercase).
	client.ActingAs(&admin).Post("/users", url.Values{
		"name": {"Vic Viewer"}, "email": {"Vic@Example.com"},
		"password": {"password123"}, "role": {"viewer"},
	}).AssertRedirectToRoute("users.index")
	client.AssertDatabaseHas("users", db.Values{
		"email": "vic@example.com", "role": "viewer",
	})
	vic, err := model.Query[models.User]().WhereEq("email", "vic@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !hash.Check("password123", vic.Password) {
		t.Fatal("created password does not verify")
	}
	client.AssertDatabaseHas("audit_logs", db.Values{
		"user_id": admin.ID, "action": "user.created",
	})

	// Validation: duplicate email, short password, unknown role.
	client.ActingAs(&admin).Post("/users", url.Values{
		"name": {"Dup"}, "email": {"vic@example.com"},
		"password": {"password123"}, "role": {"viewer"},
	}).AssertInvalid("email")
	client.ActingAs(&admin).Post("/users", url.Values{
		"name": {"Short"}, "email": {"short@example.com"},
		"password": {"short"}, "role": {"viewer"},
	}).AssertInvalid("password")
	client.ActingAs(&admin).Post("/users", url.Values{
		"name": {"Root"}, "email": {"root@example.com"},
		"password": {"password123"}, "role": {"superadmin"},
	}).AssertInvalid("role")

	// Promote to admin, reset password, demote back, delete.
	client.ActingAs(&admin).Put("/users/"+itoa(vic.ID), url.Values{
		"name": {"Vic Viewer"}, "role": {"admin"},
	}).AssertRedirectToRoute("users.index")
	client.Refresh(&vic)
	if vic.Role != models.RoleAdmin {
		t.Fatalf("role after promote = %s", vic.Role)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{
		"user_id": admin.ID, "action": "user.role_changed",
	})

	client.ActingAs(&admin).Post("/users/"+itoa(vic.ID)+"/reset-password", url.Values{
		"password": {"newpassword456"},
	}).AssertRedirectToRoute("users.index")
	client.Refresh(&vic)
	if !hash.Check("newpassword456", vic.Password) {
		t.Fatal("reset password does not verify")
	}
	client.ActingAs(&admin).Post("/users/"+itoa(vic.ID)+"/reset-password", url.Values{
		"password": {"short"},
	}).AssertInvalid("password")

	client.ActingAs(&admin).Put("/users/"+itoa(vic.ID), url.Values{
		"name": {"Vic Viewer"}, "role": {"viewer"},
	}).AssertRedirectToRoute("users.index")
	client.ActingAs(&admin).Delete("/users/" + itoa(vic.ID)).AssertRedirectToRoute("users.index")
	client.AssertDatabaseMissing("users", db.Values{"id": vic.ID})
	client.AssertDatabaseHas("audit_logs", db.Values{
		"user_id": admin.ID, "action": "user.deleted",
	})
}

// The last admin can neither be demoted nor deleted — by themselves or
// anyone — until another admin exists.
func TestLastAdminGuard(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User)
	viewer := client.Create(factories.User.State(factories.Viewer))

	// Self-demotion and self-deletion as the only admin are refused.
	client.ActingAs(&admin).Put("/users/"+itoa(admin.ID), url.Values{
		"name": {admin.Name}, "role": {"viewer"},
	}).AssertInvalid("role")
	client.ActingAs(&admin).Delete("/users/" + itoa(admin.ID)).AssertInvalid("user")
	client.Refresh(&admin)
	if admin.Role != models.RoleAdmin {
		t.Fatalf("last admin demoted: %s", admin.Role)
	}

	// With a second admin, demoting/deleting the first is fine...
	client.ActingAs(&admin).Put("/users/"+itoa(viewer.ID), url.Values{
		"name": {viewer.Name}, "role": {"admin"},
	}).AssertRedirectToRoute("users.index")
	client.Refresh(&viewer)
	client.ActingAs(&viewer).Put("/users/"+itoa(admin.ID), url.Values{
		"name": {admin.Name}, "role": {"viewer"},
	}).AssertRedirectToRoute("users.index")
	client.Refresh(&admin)
	if admin.Role != models.RoleViewer {
		t.Fatalf("demotion with second admin failed: %s", admin.Role)
	}

	// ...but now the remaining admin is protected again.
	client.ActingAs(&viewer).Delete("/users/" + itoa(viewer.ID)).AssertInvalid("user")
	client.AssertDatabaseHas("users", db.Values{"id": viewer.ID, "role": "admin"})
}

// The role column defaults to admin (pre-RBAC users and raw inserts),
// and the factory default is admin while the Viewer state is viewer.
func TestRoleDefaultsToAdmin(t *testing.T) {
	client := tests.New(t)

	// Insert without a role, as a pre-RBAC row would exist.
	if err := db.Table("users").Insert(client.Context(), db.Values{
		"name": "Legacy", "email": "legacy@example.com",
		"password": "x", "created_at": "2026-01-01 00:00:00", "updated_at": "2026-01-01 00:00:00",
	}); err != nil {
		t.Fatal(err)
	}
	legacy, err := model.Query[models.User]().WhereEq("email", "legacy@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Role != models.RoleAdmin || !legacy.IsAdmin() {
		t.Fatalf("legacy user role = %q, want admin", legacy.Role)
	}

	admin := client.Create(factories.User)
	if admin.Role != models.RoleAdmin {
		t.Fatalf("factory role = %q, want admin", admin.Role)
	}
	viewer := client.Create(factories.User.State(factories.Viewer))
	if viewer.Role != models.RoleViewer || viewer.IsAdmin() {
		t.Fatalf("viewer factory role = %q", viewer.Role)
	}
}
