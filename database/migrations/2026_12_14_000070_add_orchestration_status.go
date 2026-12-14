package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addOrchestrationStatus(ctx context.Context) error {
	stmts := []string{
		`ALTER TABLE agents ADD COLUMN status TEXT NOT NULL DEFAULT 'active'`,
		`ALTER TABLE teams ADD COLUMN status TEXT NOT NULL DEFAULT 'active'`,
		`ALTER TABLE workflow_templates ADD COLUMN status TEXT NOT NULL DEFAULT 'active'`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
