package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addConfigAndLayoutToVisualizations(ctx context.Context) error {
	return schema.Alter(ctx, "visualizations", func(table *schema.Blueprint) {
		table.Text("config_json").Default("{}")
		table.Text("layout_json").Default("{}")
	})
}
