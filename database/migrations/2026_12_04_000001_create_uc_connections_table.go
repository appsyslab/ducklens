package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createUCConnectionsTable(ctx context.Context) error {
	return schema.Create(ctx, "uc_connections", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("endpoint")
		table.String("catalog_name")
		table.String("default_schema").Default("default")
		table.String("aws_region").Default("")
		table.Text("token").Default("")
		table.Timestamps()

		table.Unique("user_id", "name")
	})
}
