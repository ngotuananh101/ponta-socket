package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createMetricSamplesTable stores periodic whole-server metric
// snapshots for the Metrics history page and alert evaluation. The
// schema builder emits equivalent DDL for SQLite (single-node) and
// Postgres (Redis scaling); counters are big integers so cumulative
// message counts cannot overflow a 32-bit column.
func createMetricSamplesTable(ctx context.Context) error {
	return schema.Create(ctx, "metric_samples", func(table *schema.Blueprint) {
		table.ID()
		table.Timestamp("sampled_at")
		table.BigInteger("connections").Default(0)
		table.BigInteger("channels").Default(0)
		table.BigInteger("apps").Default(0)
		table.BigInteger("messages_in").Default(0)
		table.BigInteger("messages_out").Default(0)
		table.BigInteger("webhook_success").Default(0)
		table.BigInteger("webhook_failed").Default(0)
		table.Timestamps()
		table.Index("sampled_at")
	})
}
