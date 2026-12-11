package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createAgentAndMissionTables(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)

	stmts := []string{
		fmt.Sprintf(`CREATE TABLE model_providers (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			name TEXT NOT NULL,
			provider_type TEXT NOT NULL,
			base_url TEXT NOT NULL DEFAULT '',
			default_model TEXT NOT NULL,
			secret_id TEXT,
			is_default INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'active',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, name),
			FOREIGN KEY (organization_id) REFERENCES organizations (id),
			FOREIGN KEY (organization_id, secret_id) REFERENCES secrets (organization_id, id)
		)`, ts, ts),

		fmt.Sprintf(`CREATE TABLE documents (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			title TEXT NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id)
		)`, ts, ts),

		// RED LINE (DOMAIN-MODEL.md §4.1): NO mode column on missions.
		fmt.Sprintf(`CREATE TABLE missions (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			team_id TEXT,
			default_agent_id TEXT,
			title TEXT NOT NULL,
			goal TEXT NOT NULL,
			status TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 1,
			created_by_user_id TEXT NOT NULL,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id),
			FOREIGN KEY (organization_id, team_id) REFERENCES teams (organization_id, id),
			FOREIGN KEY (organization_id, default_agent_id) REFERENCES agents (organization_id, id)
		)`, ts, ts),

		fmt.Sprintf(`CREATE TABLE mission_runs (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_id TEXT NOT NULL,
			status TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 1,
			agent_version_id TEXT NOT NULL DEFAULT '',
			model_provider_id TEXT,
			started_at %s,
			finished_at %s,
			error_message TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, mission_id) REFERENCES missions (organization_id, id)
		)`, ts, ts, ts, ts),

		fmt.Sprintf(`CREATE TABLE work_items (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			agent_id TEXT NOT NULL,
			agent_version_id TEXT NOT NULL,
			depends_on_json %s NOT NULL,
			status TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 1,
			priority INTEGER NOT NULL DEFAULT 0,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, js, ts, ts),

		fmt.Sprintf(`CREATE TABLE executions (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			work_item_id TEXT NOT NULL,
			agent_version_id TEXT NOT NULL,
			model_provider TEXT NOT NULL,
			model_name TEXT NOT NULL,
			status TEXT NOT NULL,
			version INTEGER NOT NULL DEFAULT 1,
			input_json %s NOT NULL,
			output_text TEXT NOT NULL DEFAULT '',
			tool_calls_json %s NOT NULL,
			input_tokens INTEGER NOT NULL DEFAULT 0,
			output_tokens INTEGER NOT NULL DEFAULT 0,
			cost_micro_usd INTEGER NOT NULL DEFAULT 0,
			error_message TEXT NOT NULL DEFAULT '',
			payload_hash TEXT NOT NULL DEFAULT '',
			started_at %s,
			finished_at %s,
			sealed_at %s,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, work_item_id) REFERENCES work_items (organization_id, id),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, js, js, ts, ts, ts, ts, ts),

		fmt.Sprintf(`CREATE TABLE usage_records (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			execution_id TEXT NOT NULL,
			model_provider TEXT NOT NULL,
			model_name TEXT NOT NULL,
			input_tokens INTEGER NOT NULL DEFAULT 0,
			output_tokens INTEGER NOT NULL DEFAULT 0,
			cost_micro_usd INTEGER NOT NULL DEFAULT 0,
			created_at %s NOT NULL,
			FOREIGN KEY (organization_id) REFERENCES organizations (id),
			FOREIGN KEY (organization_id, execution_id) REFERENCES executions (organization_id, id)
		)`, ts),

		fmt.Sprintf(`CREATE TABLE artifacts (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			execution_id TEXT NOT NULL,
			name TEXT NOT NULL,
			artifact_type TEXT NOT NULL,
			mime_type TEXT NOT NULL,
			storage_path TEXT NOT NULL,
			content_sha256 TEXT NOT NULL,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			version INTEGER NOT NULL DEFAULT 1,
			visibility TEXT NOT NULL DEFAULT 'organization',
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, ts),

		`CREATE INDEX idx_missions_org ON missions (organization_id, id)`,
		`CREATE INDEX idx_runs_org_mission ON mission_runs (organization_id, mission_id)`,
		`CREATE INDEX idx_work_items_run ON work_items (organization_id, mission_run_id)`,
		`CREATE INDEX idx_executions_run ON executions (organization_id, mission_run_id)`,
		`CREATE INDEX idx_usage_org ON usage_records (organization_id, created_at)`,
		`CREATE INDEX idx_artifacts_run ON artifacts (organization_id, mission_run_id)`,
		`CREATE INDEX idx_documents_proj ON documents (organization_id, project_id)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}

	// Sealed executions are immutable at DB level (DOMAIN-MODEL.md §6.3)
	return migrationadapter.CreateSealedImmutableTriggers(ctx, "executions", "sealed_at")
}
