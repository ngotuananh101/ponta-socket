package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addWebhookConfigToSocketApps(ctx context.Context) error {
	return schema.Alter(ctx, "socket_apps", func(table *schema.Blueprint) {
		table.String("webhook_url").Default("")
		table.JSON("webhook_events").Default("[]")
	})
}
