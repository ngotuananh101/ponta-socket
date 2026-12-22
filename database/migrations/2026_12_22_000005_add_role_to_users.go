package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addRoleToUsers adds the RBAC role column. The 'admin' default fills
// existing rows on both SQLite and Postgres, so every dashboard user
// created before RBAC keeps full access; new viewers are created
// explicitly from the Users page.
func addRoleToUsers(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.String("role").Default("admin")
	})
}
