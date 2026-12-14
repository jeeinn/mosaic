package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// addIntegrityCheckAsyncColumns supports the background inspection Job (V1.5-S3 / audit P1-7):
// a wall-clock budget and the pagination cursor so a sweep can be resumed and aborted mid-way.
func addIntegrityCheckAsyncColumns(ctx context.Context) error {
	pg := db.From(ctx).Dialect() == db.Postgres
	stmts := []string{
		`ALTER TABLE integrity_check_runs ADD COLUMN max_duration_ms INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE integrity_check_runs ADD COLUMN scan_cursor TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX idx_integrity_checks_org_status ON integrity_check_runs (organization_id, status)`,
	}
	if pg {
		stmts[0] = `ALTER TABLE integrity_check_runs ADD COLUMN IF NOT EXISTS max_duration_ms INTEGER NOT NULL DEFAULT 0`
		stmts[1] = `ALTER TABLE integrity_check_runs ADD COLUMN IF NOT EXISTS scan_cursor TEXT NOT NULL DEFAULT ''`
		stmts[2] = `CREATE INDEX IF NOT EXISTS idx_integrity_checks_org_status ON integrity_check_runs (organization_id, status)`
	}
	for i, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("integrity check async columns (stmt %d): %w", i, err)
		}
	}
	return nil
}
