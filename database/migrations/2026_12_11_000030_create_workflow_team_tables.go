package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createWorkflowTeamTables(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)

	stmts := []string{
		fmt.Sprintf(`CREATE TABLE workflow_templates (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			current_version_id TEXT,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, name),
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, ts, ts),

		fmt.Sprintf(`CREATE TABLE workflow_versions (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			workflow_template_id TEXT NOT NULL,
			version_number INTEGER NOT NULL,
			stages_json %s NOT NULL,
			payload_hash TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, workflow_template_id, version_number),
			FOREIGN KEY (organization_id, workflow_template_id) REFERENCES workflow_templates (organization_id, id)
		)`, js, ts),

		fmt.Sprintf(`CREATE TABLE project_teams (
			organization_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			team_id TEXT NOT NULL,
			created_at %s NOT NULL,
			PRIMARY KEY (organization_id, project_id, team_id),
			FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id),
			FOREIGN KEY (organization_id, team_id) REFERENCES teams (organization_id, id)
		)`, ts),

		`ALTER TABLE mission_runs ADD COLUMN workflow_version_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE mission_runs ADD COLUMN team_version_id TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE work_items ADD COLUMN node_key TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE work_items ADD COLUMN stage_name TEXT NOT NULL DEFAULT ''`,

		`CREATE INDEX idx_workflow_templates_org ON workflow_templates (organization_id)`,
		`CREATE INDEX idx_workflow_versions_tpl ON workflow_versions (organization_id, workflow_template_id)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}

	return migrationadapter.CreateAppendOnlyTriggers(ctx, "workflow_versions")
}
