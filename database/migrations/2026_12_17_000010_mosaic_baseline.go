package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

// createMosaicBaseline is the only Mosaic business schema. Framework tables
// (users, sessions, cache, jobs, durable-workflow storage) are created earlier.
// Development databases are rebuilt with migrate:fresh; there is no compatibility
// path for the removed version, snapshot, evidence, or document-history tables.
func createMosaicBaseline(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)
	stmts := []string{
		`ALTER TABLE users ADD COLUMN locale TEXT NOT NULL DEFAULT 'zh-CN'`,
		`ALTER TABLE users ADD COLUMN timezone TEXT NOT NULL DEFAULT 'UTC'`,
		`ALTER TABLE users ADD COLUMN appearance TEXT NOT NULL DEFAULT 'auto'`,

		fmt.Sprintf(`CREATE TABLE organizations (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			slug TEXT NOT NULL UNIQUE,
			created_by_user_id TEXT NOT NULL,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			FOREIGN KEY (created_by_user_id) REFERENCES users (id)
		)`, ts, ts),
		fmt.Sprintf(`CREATE TABLE organization_members (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			user_id TEXT NOT NULL,
			role TEXT NOT NULL,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, user_id),
			FOREIGN KEY (organization_id) REFERENCES organizations (id),
			FOREIGN KEY (user_id) REFERENCES users (id)
		)`, ts, ts),
		fmt.Sprintf(`CREATE TABLE workspaces (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			name TEXT NOT NULL,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, ts, ts),
		fmt.Sprintf(`CREATE TABLE projects (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'active',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, workspace_id) REFERENCES workspaces (organization_id, id)
		)`, ts, ts),
		fmt.Sprintf(`CREATE TABLE agents (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			instructions TEXT NOT NULL DEFAULT '',
			model_name TEXT NOT NULL DEFAULT 'default',
			model_provider_id TEXT NOT NULL DEFAULT '',
			capabilities_json %s NOT NULL DEFAULT '[]',
			policies_json %s NOT NULL DEFAULT '{}',
			seed_key TEXT,
			status TEXT NOT NULL DEFAULT 'active',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, js, js, ts, ts),
		fmt.Sprintf(`CREATE TABLE teams (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			members_json %s NOT NULL DEFAULT '[]',
			lead_agent_id TEXT NOT NULL DEFAULT '',
			seed_key TEXT,
			status TEXT NOT NULL DEFAULT 'active',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, workspace_id) REFERENCES workspaces (organization_id, id)
		)`, js, ts, ts),
		fmt.Sprintf(`CREATE TABLE workflow_templates (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			stages_json %s NOT NULL DEFAULT '[]',
			seed_key TEXT,
			status TEXT NOT NULL DEFAULT 'active',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, name),
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, js, ts, ts),
		fmt.Sprintf(`CREATE TABLE user_bootstrap_states (
			user_id TEXT PRIMARY KEY,
			default_organization_id TEXT NOT NULL,
			default_workspace_id TEXT NOT NULL,
			default_project_id TEXT NOT NULL,
			default_team_id TEXT NOT NULL,
			default_agent_id TEXT NOT NULL,
			bootstrapped_at %s NOT NULL,
			FOREIGN KEY (user_id) REFERENCES users (id),
			FOREIGN KEY (default_organization_id) REFERENCES organizations (id)
		)`, ts),
		fmt.Sprintf(`CREATE TABLE secrets (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			name TEXT NOT NULL,
			scope TEXT NOT NULL DEFAULT 'organization',
			provider_type TEXT NOT NULL,
			ciphertext_b64 TEXT NOT NULL,
			nonce_b64 TEXT NOT NULL,
			key_version INTEGER NOT NULL DEFAULT 1,
			masked_preview TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'active',
			created_by_user_id TEXT NOT NULL,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, name),
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, ts, ts),
		fmt.Sprintf(`CREATE TABLE events (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			event_type TEXT NOT NULL,
			actor_user_id TEXT NOT NULL DEFAULT '',
			request_id TEXT NOT NULL DEFAULT '',
			payload_json %s NOT NULL,
			occurred_at %s NOT NULL,
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, js, ts),
		fmt.Sprintf(`CREATE TABLE audit_logs (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			actor_user_id TEXT NOT NULL DEFAULT '',
			action TEXT NOT NULL,
			target_type TEXT NOT NULL,
			target_id TEXT NOT NULL,
			result TEXT NOT NULL,
			request_id TEXT NOT NULL DEFAULT '',
			payload_json %s NOT NULL,
			payload_hash TEXT NOT NULL,
			created_at %s NOT NULL,
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, js, ts),
		fmt.Sprintf(`CREATE TABLE idempotency_records (
			organization_id TEXT NOT NULL,
			endpoint TEXT NOT NULL,
			idempotency_key TEXT NOT NULL,
			request_hash TEXT NOT NULL,
			status_code INTEGER NOT NULL,
			response_body TEXT NOT NULL,
			created_at %s NOT NULL,
			expires_at %s NOT NULL,
			PRIMARY KEY (organization_id, endpoint, idempotency_key)
		)`, ts, ts),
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
			archived_at %s,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id)
		)`, ts, ts, ts),
		fmt.Sprintf(`CREATE TABLE missions (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			team_id TEXT,
			default_agent_id TEXT,
			workflow_template_id TEXT NOT NULL DEFAULT '',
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
			agent_id TEXT NOT NULL DEFAULT '',
			team_id TEXT NOT NULL DEFAULT '',
			workflow_template_id TEXT NOT NULL DEFAULT '',
			goal TEXT NOT NULL DEFAULT '',
			background TEXT NOT NULL DEFAULT '',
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
			node_key TEXT NOT NULL DEFAULT '',
			stage_name TEXT NOT NULL DEFAULT '',
			stage_role TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			agent_id TEXT NOT NULL DEFAULT '',
			team_id TEXT NOT NULL DEFAULT '',
			step TEXT NOT NULL DEFAULT 'agent',
			depends_on_json %s NOT NULL DEFAULT '[]',
			parent_node_key TEXT NOT NULL DEFAULT '',
			pause_after INTEGER NOT NULL DEFAULT 0,
			round INTEGER NOT NULL DEFAULT 1,
			supersedes_work_item_id TEXT NOT NULL DEFAULT '',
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
			agent_id TEXT NOT NULL DEFAULT '',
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
		fmt.Sprintf(`CREATE TABLE run_specs (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL UNIQUE,
			spec_json %s NOT NULL,
			spec_hash TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, js, ts),
		fmt.Sprintf(`CREATE TABLE run_controls (
			mission_run_id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			durable_workflow_id TEXT NOT NULL DEFAULT '',
			pause_work_item_id TEXT NOT NULL DEFAULT '',
			pause_token TEXT NOT NULL DEFAULT '',
			updated_at %s NOT NULL,
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, ts),
		fmt.Sprintf(`CREATE TABLE approvals (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			work_item_id TEXT NOT NULL DEFAULT '',
			stage_name TEXT NOT NULL,
			workflow_token TEXT NOT NULL DEFAULT '',
			is_final_gate INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL,
			requested_reason TEXT NOT NULL DEFAULT '',
			decided_by_user_id TEXT NOT NULL DEFAULT '',
			decision_note TEXT NOT NULL DEFAULT '',
			snapshot_hash TEXT NOT NULL DEFAULT '',
			payload_hash TEXT NOT NULL DEFAULT '',
			sealed_at %s,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, ts, ts, ts),
		fmt.Sprintf(`CREATE TABLE execution_leases (
			work_item_id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			execution_id TEXT NOT NULL,
			lease_owner TEXT NOT NULL,
			lease_expires_at %s NOT NULL,
			heartbeat_at %s NOT NULL,
			attempt_number INTEGER NOT NULL DEFAULT 1,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			FOREIGN KEY (organization_id, work_item_id) REFERENCES work_items (organization_id, id)
		)`, ts, ts, ts, ts),
		fmt.Sprintf(`CREATE TABLE side_effect_records (
			organization_id TEXT NOT NULL,
			idempotency_key TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			execution_id TEXT NOT NULL,
			tool_name TEXT NOT NULL,
			status TEXT NOT NULL,
			output_text TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			PRIMARY KEY (organization_id, idempotency_key),
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, ts),
		fmt.Sprintf(`CREATE TABLE quotas (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL UNIQUE,
			max_mission_cost_micro_usd BIGINT NOT NULL DEFAULT 50000000,
			daily_model_calls BIGINT NOT NULL DEFAULT 1000,
			max_concurrent_missions BIGINT NOT NULL DEFAULT 5,
			updated_at %s NOT NULL,
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, ts),
		fmt.Sprintf(`CREATE TABLE project_teams (
			organization_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			team_id TEXT NOT NULL,
			created_at %s NOT NULL,
			PRIMARY KEY (organization_id, project_id, team_id),
			FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id),
			FOREIGN KEY (organization_id, team_id) REFERENCES teams (organization_id, id)
		)`, ts),
		fmt.Sprintf(`CREATE TABLE project_repos (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			clone_url TEXT NOT NULL,
			secret_id TEXT NOT NULL DEFAULT '',
			deploy_credential_id TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, project_id, clone_url),
			FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id)
		)`, ts),
		fmt.Sprintf(`CREATE TABLE deploy_credentials (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			scope_type TEXT NOT NULL,
			scope_id TEXT NOT NULL,
			name TEXT NOT NULL,
			public_key TEXT NOT NULL,
			fingerprint TEXT NOT NULL,
			secret_id TEXT NOT NULL,
			host_fingerprint TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'active',
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id) REFERENCES organizations (id),
			FOREIGN KEY (organization_id, secret_id) REFERENCES secrets (organization_id, id)
		)`, ts, ts),
		fmt.Sprintf(`CREATE TABLE webhook_endpoints (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			url TEXT NOT NULL,
			secret_id TEXT NOT NULL,
			events_json %s NOT NULL,
			status TEXT NOT NULL,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id) REFERENCES organizations (id),
			FOREIGN KEY (organization_id, secret_id) REFERENCES secrets (organization_id, id)
		)`, js, ts, ts),
		fmt.Sprintf(`CREATE TABLE mission_context_refs (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_id TEXT NOT NULL,
			source_type TEXT NOT NULL,
			source_id TEXT NOT NULL,
			source_hash TEXT NOT NULL DEFAULT '',
			usage TEXT NOT NULL DEFAULT 'context',
			created_by_user_id TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, mission_id, source_type, source_id),
			FOREIGN KEY (organization_id, mission_id) REFERENCES missions (organization_id, id)
		)`, ts),
		fmt.Sprintf(`CREATE TABLE mission_relationships (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			source_mission_id TEXT NOT NULL,
			target_mission_id TEXT NOT NULL,
			relation_type TEXT NOT NULL,
			created_by_user_id TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, target_mission_id, relation_type),
			FOREIGN KEY (organization_id, source_mission_id) REFERENCES missions (organization_id, id),
			FOREIGN KEY (organization_id, target_mission_id) REFERENCES missions (organization_id, id)
		)`, ts),
	}
	if db.From(ctx).Dialect() == db.Postgres {
		stmts[0] = `ALTER TABLE users ADD COLUMN IF NOT EXISTS locale TEXT NOT NULL DEFAULT 'zh-CN'`
		stmts[1] = `ALTER TABLE users ADD COLUMN IF NOT EXISTS timezone TEXT NOT NULL DEFAULT 'UTC'`
		stmts[2] = `ALTER TABLE users ADD COLUMN IF NOT EXISTS appearance TEXT NOT NULL DEFAULT 'auto'`
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("mosaic baseline: %w", err)
		}
	}
	indexes := []string{
		`CREATE INDEX idx_org_members_user ON organization_members (user_id)`,
		`CREATE INDEX idx_workspaces_org ON workspaces (organization_id)`,
		`CREATE INDEX idx_projects_org_ws ON projects (organization_id, workspace_id)`,
		`CREATE UNIQUE INDEX idx_agents_seed_key ON agents (organization_id, seed_key) WHERE seed_key IS NOT NULL`,
		`CREATE UNIQUE INDEX idx_teams_seed_key ON teams (organization_id, seed_key) WHERE seed_key IS NOT NULL`,
		`CREATE UNIQUE INDEX idx_workflow_templates_seed_key ON workflow_templates (organization_id, seed_key) WHERE seed_key IS NOT NULL`,
		`CREATE INDEX idx_secrets_org ON secrets (organization_id)`,
		`CREATE INDEX idx_events_org_type ON events (organization_id, event_type, id)`,
		`CREATE INDEX idx_audit_logs_org_id ON audit_logs (organization_id, id)`,
		`CREATE INDEX idx_missions_org ON missions (organization_id, id)`,
		`CREATE INDEX idx_runs_org_mission ON mission_runs (organization_id, mission_id)`,
		`CREATE INDEX idx_work_items_run ON work_items (organization_id, mission_run_id)`,
		`CREATE INDEX idx_executions_run ON executions (organization_id, mission_run_id)`,
		`CREATE INDEX idx_usage_org ON usage_records (organization_id, created_at)`,
		`CREATE INDEX idx_artifacts_run ON artifacts (organization_id, mission_run_id)`,
		`CREATE INDEX idx_documents_proj ON documents (organization_id, project_id)`,
		`CREATE INDEX idx_approvals_org_status ON approvals (organization_id, status)`,
		`CREATE INDEX idx_approvals_run ON approvals (organization_id, mission_run_id)`,
		`CREATE INDEX idx_leases_org_exp ON execution_leases (organization_id, lease_expires_at)`,
		`CREATE INDEX idx_project_repos_project ON project_repos (organization_id, project_id)`,
		`CREATE INDEX idx_deploy_credentials_scope ON deploy_credentials (organization_id, scope_type, scope_id)`,
		`CREATE INDEX idx_webhook_endpoints_org ON webhook_endpoints (organization_id, status)`,
	}
	for _, stmt := range indexes {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("mosaic baseline index: %w", err)
		}
	}
	if err := migrationadapter.CreateAppendOnlyTriggers(ctx, "audit_logs"); err != nil {
		return err
	}
	if err := migrationadapter.CreateAppendOnlyTriggers(ctx, "run_specs"); err != nil {
		return err
	}
	if err := migrationadapter.CreateSealedImmutableTriggers(ctx, "executions", "sealed_at"); err != nil {
		return err
	}
	return migrationadapter.CreateSealedImmutableTriggers(ctx, "approvals", "sealed_at")
}
