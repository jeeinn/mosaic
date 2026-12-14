package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addMissionWorkflowTemplate(ctx context.Context) error {
	_, err := db.Exec(ctx,
		`ALTER TABLE missions ADD COLUMN workflow_template_id TEXT NOT NULL DEFAULT ''`)
	return err
}
