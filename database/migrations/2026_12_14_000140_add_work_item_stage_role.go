package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// addWorkItemStageRole makes stage semantics explicit (P2-2): execution dispatches on
// work_items.stage_role instead of pattern-matching the (renameable) stage_name.
// Historical rows are backfilled from stage_name so behaviour is unchanged.
func addWorkItemStageRole(ctx context.Context) error {
	stmts := []string{
		`ALTER TABLE work_items ADD COLUMN stage_role TEXT NOT NULL DEFAULT ''`,
		`UPDATE work_items SET stage_role = 'report' WHERE stage_role = '' AND LOWER(TRIM(stage_name)) = 'report'`,
		`UPDATE work_items SET stage_role = 'writing' WHERE stage_role = '' AND LOWER(TRIM(stage_name)) = 'writing'`,
		`UPDATE work_items SET stage_role = 'develop' WHERE stage_role = '' AND LOWER(TRIM(stage_name)) = 'develop'`,
		`UPDATE work_items SET stage_role = 'test' WHERE stage_role = '' AND LOWER(TRIM(stage_name)) = 'test'`,
		`UPDATE work_items SET stage_role = 'planning' WHERE stage_role = '' AND LOWER(TRIM(stage_name)) = 'planning'`,
		`UPDATE work_items SET stage_role = 'research' WHERE stage_role = '' AND LOWER(TRIM(stage_name)) = 'research'`,
		`UPDATE work_items SET stage_role = 'review' WHERE stage_role = '' AND LOWER(TRIM(stage_name)) = 'review'`,
	}
	if db.From(ctx).Dialect() == db.Postgres {
		stmts[0] = `ALTER TABLE work_items ADD COLUMN IF NOT EXISTS stage_role TEXT NOT NULL DEFAULT ''`
	}
	for i, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			// Backfill statements are best-effort: an empty stage_role still works via the
			// legacy name fallback in domain/workflow.ResolveStageRole.
			if i == 0 {
				return fmt.Errorf("add work_items.stage_role: %w", err)
			}
		}
	}
	return nil
}
