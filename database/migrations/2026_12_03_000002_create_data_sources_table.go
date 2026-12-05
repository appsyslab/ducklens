package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createDataSourcesTable(ctx context.Context) error {
	return schema.Create(ctx, "data_sources", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("path")
		table.String("source_type").Default("local")
		table.String("format").Default("parquet")
		table.ForeignID("s3_profile_id").Nullable().Constrained().NullOnDelete()
		table.Text("options_json").Default("{}")
		table.Timestamps()

		table.Unique("user_id", "name")
	})
}
