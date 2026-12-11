package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createReliabilityGovernanceTables(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)

	stmts := []string{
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

		fmt.Sprintf(`CREATE TABLE integrity_check_runs (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			status TEXT NOT NULL,
			checked_runs INTEGER NOT NULL DEFAULT 0,
			verified_runs INTEGER NOT NULL DEFAULT 0,
			tampered_runs INTEGER NOT NULL DEFAULT 0,
			batch_size INTEGER NOT NULL DEFAULT 25,
			sleep_ms INTEGER NOT NULL DEFAULT 200,
			issues_json %s NOT NULL,
			started_at %s NOT NULL,
			finished_at %s NOT NULL,
			created_at %s NOT NULL,
			FOREIGN KEY (organization_id) REFERENCES organizations (id)
		)`, js, ts, ts, ts),

		`CREATE INDEX idx_approvals_org_status ON approvals (organization_id, status)`,
		`CREATE INDEX idx_approvals_run ON approvals (organization_id, mission_run_id)`,
		`CREATE INDEX idx_leases_org_exp ON execution_leases (organization_id, lease_expires_at)`,
		`CREATE INDEX idx_integrity_checks_org ON integrity_check_runs (organization_id, id)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}

	// Sealed approval decisions are immutable at DB level (DOMAIN-MODEL.md §6.3)
	return migrationadapter.CreateSealedImmutableTriggers(ctx, "approvals", "sealed_at")
}
