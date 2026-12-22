package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWebhookDeliveriesTable(ctx context.Context) error {
	return schema.Create(ctx, "webhook_deliveries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("socket_app_id").Nullable().References("socket_apps").NullOnDelete()
		table.String("app_id")
		table.String("app_name").Default("")
		table.String("url")
		table.JSON("events").Default("[]")
		table.Text("payload")
		table.String("status")
		table.Integer("http_status").Default(0)
		table.Integer("attempts").Default(0)
		table.Text("error").Default("")
		table.Timestamps()
		table.Index("app_id", "created_at")
		table.Index("status")
	})
}
