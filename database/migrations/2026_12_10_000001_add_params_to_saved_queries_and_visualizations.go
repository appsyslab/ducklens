package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func addParamsToSavedQueriesAndVisualizations(ctx context.Context) error {
	if err := schema.Alter(ctx, "saved_queries", func(table *schema.Blueprint) {
		table.Text("params_json").Default("[]")
	}); err != nil {
		return err
	}

	return schema.Alter(ctx, "visualizations", func(table *schema.Blueprint) {
		table.Text("params_json").Default("[]")
	})
}
