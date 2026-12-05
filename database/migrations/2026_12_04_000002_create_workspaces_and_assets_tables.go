package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createWorkspacesAndAssetsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "workspaces", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("description").Default("")
		table.Timestamps()

		table.Unique("user_id", "name")
	}); err != nil {
		return err
	}

	if err := schema.Alter(ctx, "data_sources", func(table *schema.Blueprint) {
		table.ForeignID("workspace_id").Nullable().Constrained().CascadeOnDelete()
	}); err != nil {
		return err
	}

	if err := schema.Alter(ctx, "query_histories", func(table *schema.Blueprint) {
		table.ForeignID("workspace_id").Nullable().Constrained().CascadeOnDelete()
	}); err != nil {
		return err
	}

	if err := schema.Create(ctx, "saved_queries", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("sql")
		table.Text("result_snapshot_json").Default("")
		table.Timestamps()

		table.Index("workspace_id", "created_at")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "visualizations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("chart_type").Default("bar")
		table.Text("sql")
		table.String("x_column")
		table.String("y_column")
		table.Text("data_json").Default("[]")
		table.Timestamps()

		table.Index("workspace_id", "created_at")
	})
}
