package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createEvidenceLedgerTables(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	js := migrationadapter.JSONType(ctx)

	stmts := []string{
		fmt.Sprintf(`CREATE TABLE run_snapshots (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL UNIQUE,
			workflow_version_id TEXT NOT NULL DEFAULT '',
			team_version_id TEXT NOT NULL DEFAULT '',
			agent_version_ids_json %s NOT NULL,
			plan_snapshot_json %s NOT NULL,
			config_snapshot_hash TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, js, js, ts),

		fmt.Sprintf(`CREATE TABLE evidence_ledger (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			mission_run_id TEXT NOT NULL,
			seq INTEGER NOT NULL,
			record_type TEXT NOT NULL,
			record_id TEXT NOT NULL,
			payload_json %s NOT NULL,
			payload_hash TEXT NOT NULL,
			prev_chain_hash TEXT NOT NULL,
			chain_hash TEXT NOT NULL,
			created_at %s NOT NULL,
			UNIQUE (mission_run_id, seq),
			FOREIGN KEY (organization_id, mission_run_id) REFERENCES mission_runs (organization_id, id)
		)`, js, ts),

		`CREATE INDEX idx_evidence_org_run ON evidence_ledger (organization_id, mission_run_id, seq)`,
	}

	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return err
		}
	}

	// Enforce DB-level Append-Only on both snapshot & evidence ledger tables (DOMAIN-MODEL.md §6.3)
	for _, tbl := range []string{"run_snapshots", "evidence_ledger"} {
		if err := migrationadapter.CreateAppendOnlyTriggers(ctx, tbl); err != nil {
			return err
		}
	}
	return nil
}
