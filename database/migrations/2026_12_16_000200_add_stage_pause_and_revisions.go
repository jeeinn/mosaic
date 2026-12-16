package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func addStagePauseAndRevisions(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	alters := []string{
		`ALTER TABLE work_items ADD COLUMN pause_after INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE work_items ADD COLUMN round INTEGER NOT NULL DEFAULT 1`,
		`ALTER TABLE work_items ADD COLUMN supersedes_work_item_id TEXT NOT NULL DEFAULT ''`,
	}
	if db.From(ctx).Dialect() == db.Postgres {
		alters = []string{
			`ALTER TABLE work_items ADD COLUMN IF NOT EXISTS pause_after INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE work_items ADD COLUMN IF NOT EXISTS round INTEGER NOT NULL DEFAULT 1`,
			`ALTER TABLE work_items ADD COLUMN IF NOT EXISTS supersedes_work_item_id TEXT NOT NULL DEFAULT ''`,
		}
	}
	for _, stmt := range alters {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("stage pause columns: %w", err)
		}
	}
	stmts := []string{
		fmt.Sprintf(`CREATE TABLE run_controls (
			mission_run_id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			durable_workflow_id TEXT NOT NULL DEFAULT '',
			pause_work_item_id TEXT NOT NULL DEFAULT '',
			pause_token TEXT NOT NULL DEFAULT '',
			updated_at %s NOT NULL,
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, ts),
		fmt.Sprintf(`CREATE TABLE run_revisions (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			round INTEGER NOT NULL,
			kind TEXT NOT NULL,
			target_work_item_id TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, ts),
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("stage pause tables: %w", err)
		}
	}
	return migrationadapter.CreateAppendOnlyTriggers(ctx, "run_revisions")
}
