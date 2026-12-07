package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// Saved run secrets (login, token, run variables), encrypted with APP_KEY.
func addSecretsToProfilesTable(ctx context.Context) error {
	return schema.Alter(ctx, "profiles", func(table *schema.Blueprint) {
		table.Text("secrets").Nullable()
	})
}
