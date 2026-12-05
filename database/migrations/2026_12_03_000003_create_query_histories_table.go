package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createQueryHistoriesTable(ctx context.Context) error {
	return schema.Create(ctx, "query_histories", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.Text("sql")
		table.String("status").Default("ok")
		table.BigInteger("row_count").Default(0)
		table.BigInteger("duration_ms").Default(0)
		table.Text("error_message").Default("")
		table.Timestamps()

		table.Index("user_id", "created_at")
	})
}
