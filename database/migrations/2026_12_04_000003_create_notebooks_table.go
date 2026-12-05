package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createNotebooksTable(ctx context.Context) error {
	return schema.Create(ctx, "notebooks", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("cells_json").Default("[]")
		table.Timestamps()

		table.Index("workspace_id", "updated_at")
	})
}
