package commands

import (
	"context"
	"flag"
	"fmt"

	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"app/models"
)

// CreateAdmin creates (or resets the password of) a dashboard admin user.
//
//	laravel admin:create --email=you@example.com --password='...' --name='You'
type CreateAdmin struct {
	email    string
	password string
	name     string
}

func (*CreateAdmin) Name() string        { return "admin:create" }
func (*CreateAdmin) Description() string { return "Create or update a dashboard admin user" }

func (c *CreateAdmin) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.email, "email", "", "Admin email (required)")
	flags.StringVar(&c.password, "password", "", "Admin password (required, min 8 chars)")
	flags.StringVar(&c.name, "name", "Admin", "Display name")
}

func (c *CreateAdmin) Run(ctx context.Context, out *console.Console) error {
	if c.email == "" || len(c.password) < 8 {
		return fmt.Errorf("--email and --password (min 8 chars) are required")
	}
	hashed, err := hash.Make(ctx, c.password)
	if err != nil {
		return err
	}
	existing, err := model.Query[models.User]().WhereEq("email", c.email).First(ctx)
	if err == nil {
		if err := model.Update(ctx, &existing, db.Values{"name": c.name, "password": hashed, "role": string(models.RoleAdmin)}); err != nil {
			return err
		}
		out.Successf("Updated admin %s.", c.email)
		return nil
	}
	user := models.User{Name: c.name, Email: c.email, Password: hashed, Role: models.RoleAdmin}
	if err := model.Create(ctx, &user); err != nil {
		return err
	}
	out.Successf("Created admin %s.", c.email)
	return nil
}
