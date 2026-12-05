package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createS3ProfilesTable(ctx context.Context) error {
	return schema.Create(ctx, "s3_profiles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("auth_type").Default("credential_chain")
		table.String("region").Default("us-east-1")
		table.String("endpoint").Default("")
		table.String("url_style").Default("vhost")
		table.String("aws_profile").Default("")
		table.String("access_key_id").Default("")
		table.Text("secret_access_key").Default("")
		table.Text("session_token").Default("")
		table.Timestamps()

		table.Unique("user_id", "name")
	})
}
