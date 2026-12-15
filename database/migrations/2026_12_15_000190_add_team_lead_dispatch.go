package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// addTeamLeadDispatch stores the team lead on each immutable team version and
// lets work items record which outer team node they belong to.
func addTeamLeadDispatch(ctx context.Context) error {
	stmts := []string{
		`ALTER TABLE team_versions ADD COLUMN lead_agent_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE work_items ADD COLUMN parent_node_key TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE work_items ADD COLUMN team_version_id TEXT NOT NULL DEFAULT ''`,
	}
	if db.From(ctx).Dialect() == db.Postgres {
		stmts = []string{
			`ALTER TABLE team_versions ADD COLUMN IF NOT EXISTS lead_agent_id TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE work_items ADD COLUMN IF NOT EXISTS parent_node_key TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE work_items ADD COLUMN IF NOT EXISTS team_version_id TEXT NOT NULL DEFAULT ''`,
		}
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("team lead dispatch: %w", err)
		}
	}
	return nil
}
