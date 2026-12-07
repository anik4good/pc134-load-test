package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createLoadtestTables(ctx context.Context) error {
	err := schema.Create(ctx, "profiles", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.Text("description").Default("")
		table.String("base_url")
		table.JSON("auth")
		table.JSON("variables")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	err = schema.Create(ctx, "endpoints", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("profile_id").Constrained().CascadeOnDelete()
		table.String("method").Length(10)
		table.String("path").Length(1000)
		table.Text("body").Default("")
		table.String("auth").Length(20).Default("inherit")
		table.Integer("expect").Default(200)
		table.Integer("weight").Default(1)
		table.String("group_name").Default("")
		table.String("description").Default("")
		table.Timestamps()
	})
	if err != nil {
		return err
	}

	return schema.Create(ctx, "runs", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("profile_id").Nullable().References("profiles").NullOnDelete()
		table.String("name")
		table.String("suite").Default("")
		table.JSON("config")
		table.String("status").Length(20).Default("queued")
		table.Integer("exit_code").Nullable()
		table.Text("error").Default("")
		table.Boolean("cancel_requested").Default(false)
		table.Timestamp("started_at").Nullable()
		table.Timestamp("finished_at").Nullable()
		table.Timestamp("heartbeat_at").Nullable()
		table.JSON("summary").Nullable()
		table.String("report_path").Default("")
		table.Timestamps()

		table.Index("status")
	})
}
