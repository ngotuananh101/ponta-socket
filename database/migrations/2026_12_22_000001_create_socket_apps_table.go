package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createSocketAppsTable(ctx context.Context) error {
	return schema.Create(ctx, "socket_apps", func(table *schema.Blueprint) {
		table.ID()
		table.String("app_id").Unique()
		table.String("key").Unique()
		table.String("secret")
		table.String("name")
		table.JSON("allowed_origins").Default("[]")
		table.Boolean("enabled").Default(true)
		table.Integer("max_connections").Default(0)
		table.Integer("max_channels_per_connection").Default(100)
		table.Integer("max_message_size").Default(10240)
		table.Timestamps()
	})
}
