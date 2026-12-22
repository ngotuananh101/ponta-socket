package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAlertTables adds alert_rules and alert_events. The schema
// builder emits equivalent DDL for SQLite (single-node) and Postgres
// (Redis scaling). Threshold/value are doubles because rate metrics
// are fractional; window/cooldown are whole seconds.
func createAlertTables(ctx context.Context) error {
	if err := schema.Create(ctx, "alert_rules", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("metric")
		table.String("operator")
		table.Double("threshold").Default(0)
		table.BigInteger("window_seconds").Default(300)
		table.BigInteger("cooldown_seconds").Default(900)
		table.String("webhook_url")
		table.String("secret").Default("")
		table.Boolean("enabled").Default(true)
		table.String("state").Default("ok")
		table.Double("last_value").Nullable()
		table.Timestamp("last_fired_at").Nullable()
		table.Timestamp("last_resolved_at").Nullable()
		table.Timestamps()
		table.Index("enabled")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "alert_events", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("alert_rule_id").Nullable().References("alert_rules").NullOnDelete()
		table.String("rule_name")
		table.String("metric")
		table.String("status")
		table.Double("value").Default(0)
		table.Double("threshold").Default(0)
		table.String("webhook_url").Default("")
		table.String("delivery").Default("failed")
		table.Integer("http_status").Default(0)
		table.Integer("attempts").Default(0)
		table.Text("error").Default("")
		table.Timestamps()
		table.Index("alert_rule_id", "created_at")
		table.Index("created_at")
	})
}
