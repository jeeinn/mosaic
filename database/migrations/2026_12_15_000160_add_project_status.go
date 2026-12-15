package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// addProjectStatus introduces project archiving (D1): projects.status is
// 'active' or 'archived'. Archived projects stay fully readable for
// provenance but reject new missions; deletion is only allowed while empty.
func addProjectStatus(ctx context.Context) error {
	stmt := `ALTER TABLE projects ADD COLUMN status TEXT NOT NULL DEFAULT 'active'`
	if db.From(ctx).Dialect() == db.Postgres {
		stmt = `ALTER TABLE projects ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active'`
	}
	if _, err := db.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("add projects.status: %w", err)
	}
	return nil
}
