package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createContractsTables(ctx context.Context) error {
	if err := schema.Create(ctx, "contracts", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.Text("target_json")
		table.Text("yaml_spec")
		table.String("last_status").Default("")
		table.Timestamp("last_run_at").Nullable()
		table.Timestamps()

		table.Index("workspace_id", "updated_at")
	}); err != nil {
		return err
	}

	return schema.Create(ctx, "contract_runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("contract_id").Constrained().CascadeOnDelete()
		table.ForeignID("workspace_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("status")
		table.BigInteger("row_count").Default(0)
		table.Integer("error_count").Default(0)
		table.Integer("warn_count").Default(0)
		table.Text("result_json")
		table.BigInteger("duration_ms").Default(0)
		table.Timestamp("created_at").Nullable()

		table.Index("contract_id", "created_at")
	})
}
