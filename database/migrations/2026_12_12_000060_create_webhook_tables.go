package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createWebhookTables(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)

	stmts := []string{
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
		`CREATE INDEX idx_webhook_endpoints_org ON webhook_endpoints (organization_id, status)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return nil
}
