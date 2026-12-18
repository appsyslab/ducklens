package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDataDiffsTable(ctx context.Context) error {
	return schema.Create(ctx, "data_diffs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("left_target_json")
		table.Text("right_target_json")
		table.Text("key_columns_json")
		table.Integer("sample_pct").Default(100)
		table.Timestamps()

		table.Index("workspace_id", "updated_at")
	})
}
