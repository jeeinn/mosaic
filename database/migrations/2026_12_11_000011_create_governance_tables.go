package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createGovernanceTables(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)

	stmts := []string{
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

		`CREATE INDEX idx_secrets_org ON secrets (organization_id)`,
		`CREATE INDEX idx_events_org_type ON events (organization_id, event_type, id)`,
		`CREATE INDEX idx_audit_logs_org_id ON audit_logs (organization_id, id)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}

	// Enforce Append-Only on audit_logs (DOMAIN-MODEL.md §6.3)
	return migrationadapter.CreateAppendOnlyTriggers(ctx, "audit_logs")
}
