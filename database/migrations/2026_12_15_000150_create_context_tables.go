package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createContextTables(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)
	stmts := []string{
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
		fmt.Sprintf(`CREATE TABLE run_context_manifests (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			manifest_json %s NOT NULL,
			manifest_hash TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, mission_run_id),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, js, ts),
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return migrationadapter.CreateAppendOnlyTriggers(ctx, "run_context_manifests")
}
