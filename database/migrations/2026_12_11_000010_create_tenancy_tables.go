package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createTenancyTables(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)

	stmts := []string{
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
			kind TEXT NOT NULL DEFAULT 'general',
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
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
			current_version_id TEXT,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, ts, ts),

		fmt.Sprintf(`CREATE TABLE agent_versions (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			agent_id TEXT NOT NULL,
			version_number INTEGER NOT NULL,
			instructions TEXT NOT NULL,
			model_name TEXT NOT NULL,
			capabilities_json %s NOT NULL,
			policies_json %s NOT NULL,
			payload_hash TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, agent_id, version_number),
			FOREIGN KEY (organization_id, agent_id) REFERENCES agents (organization_id, id)
		)`, js, js, ts),

		fmt.Sprintf(`CREATE TABLE teams (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			workspace_id TEXT NOT NULL,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			current_version_id TEXT,
			created_at %s NOT NULL,
			updated_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, workspace_id) REFERENCES workspaces (organization_id, id)
		)`, ts, ts),

		fmt.Sprintf(`CREATE TABLE team_versions (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			team_id TEXT NOT NULL,
			version_number INTEGER NOT NULL,
			members_json %s NOT NULL,
			payload_hash TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, team_id, version_number),
			FOREIGN KEY (organization_id, team_id) REFERENCES teams (organization_id, id)
		)`, js, ts),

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

		`CREATE INDEX idx_org_members_user ON organization_members (user_id)`,
		`CREATE INDEX idx_workspaces_org ON workspaces (organization_id)`,
		`CREATE INDEX idx_projects_org_ws ON projects (organization_id, workspace_id)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}

	// Enforce Append-Only on version snapshot tables (DOMAIN-MODEL.md §6.3)
	for _, tbl := range []string{"agent_versions", "team_versions"} {
		if err := migrationadapter.CreateAppendOnlyTriggers(ctx, tbl); err != nil {
			return err
		}
	}
	return nil
}
