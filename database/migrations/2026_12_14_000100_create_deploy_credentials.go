package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createDeployCredentials(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	stmts := []string{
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
		`CREATE INDEX idx_deploy_credentials_scope ON deploy_credentials (organization_id, scope_type, scope_id)`,
		`ALTER TABLE project_repos ADD COLUMN deploy_credential_id TEXT NOT NULL DEFAULT ''`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
