package seeders

import (
	"context"
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
	"app/services"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database, WithoutEvents: true},
}

// database seeds the first admin (from ADMIN_EMAIL / ADMIN_PASSWORD env)
// and, unless SEED_DEMO_APP=false, one demo socket app whose credentials
// are printed once here for local development.
func database(ctx context.Context) error {
	svc := services.From(ctx)

	if svc.AdminEmail != "" && svc.AdminPassword != "" {
		if _, err := model.Query[models.User]().WhereEq("email", svc.AdminEmail).First(ctx); err != nil {
			hashed, err := hash.Make(ctx, svc.AdminPassword)
			if err != nil {
				return err
			}
			admin := models.User{Name: "Admin", Email: svc.AdminEmail, Password: hashed, Role: models.RoleAdmin}
			if err := model.Create(ctx, &admin); err != nil {
				return err
			}
			fmt.Printf("Seeded admin user %s\n", svc.AdminEmail)
		}
	} else {
		fmt.Println("ADMIN_EMAIL/ADMIN_PASSWORD not set: skipping admin seed. Create one with: laravel admin:create --email=you@example.com --password='...'")
	}

	if svc.SeedDemoApp {
		count, err := model.Query[models.SocketApp]().Count(ctx)
		if err != nil {
			return err
		}
		if count == 0 {
			app := models.NewSocketApp("Demo App", []string{"*"})
			if err := model.Create(ctx, &app); err != nil {
				return err
			}
			fmt.Printf("\nDemo socket app created (dev only — rotate or delete before production):\n  app_id: %s\n  key:    %s\n  secret: %s\n\n", app.AppID, app.Key, app.Secret)
		}
	}
	return nil
}
