package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// Topological FK order of Mosaic domain tables (SSOT: ARCHITECTURE.md §6.4).
var domainTables = []string{
	"users",
	"organizations",
	"organization_members",
	"workspaces",
	"projects",
	"project_repos",
	"agents",
	"agent_versions",
	"teams",
	"team_versions",
	"user_bootstrap_states",
	"secrets",
	"events",
	"audit_logs",
	"idempotency_records",
	"model_providers",
	"documents",
	"workflow_templates",
	"workflow_versions",
	"project_teams",
	"missions",
	"mission_runs",
	"work_items",
	"executions",
	"usage_records",
	"artifacts",
	"run_snapshots",
	"evidence_ledger",
	"approvals",
	"execution_leases",
	"side_effect_records",
	"quotas",
	"integrity_check_runs",
}

func main() {
	sqlitePath := flag.String("sqlite", "storage/mosaic.sqlite", "Path to source SQLite database file")
	pgDSN := flag.String("pg", "", "Target PostgreSQL connection DSN (schema must already be migrated)")
	flag.Parse()

	if strings.TrimSpace(*pgDSN) == "" {
		log.Fatal("--pg DSN is required")
	}

	ctx := context.Background()
	src, err := sql.Open("sqlite", *sqlitePath)
	if err != nil {
		log.Fatalf("open sqlite: %v", err)
	}
	defer src.Close()

	dst, err := sql.Open("pgx", *pgDSN)
	if err != nil {
		log.Fatalf("open postgres: %v", err)
	}
	defer dst.Close()

	if err := dst.PingContext(ctx); err != nil {
		log.Fatalf("ping postgres: %v", err)
	}

	totalCopied := 0
	for _, tbl := range domainTables {
		n, err := copyTable(ctx, src, dst, tbl)
		if err != nil {
			log.Fatalf("migrate table %s failed: %v", tbl, err)
		}
		if err := verifyCount(ctx, src, dst, tbl); err != nil {
			log.Fatalf("verify table %s failed: %v", tbl, err)
		}
		totalCopied += n
		if n > 0 {
			fmt.Printf("  %-24s %d rows migrated & verified\n", tbl, n)
		}
	}

	fmt.Printf("OK: SQLite -> PostgreSQL migration completed (%d tables checked, %d total rows copied & verified).\n", len(domainTables), totalCopied)
}

func copyTable(ctx context.Context, src, dst *sql.DB, table string) (int, error) {
	rows, err := src.QueryContext(ctx, "SELECT * FROM "+table)
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return 0, err
	}

	placeholders := make([]string, len(cols))
	for i := range cols {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
	}
	insertSQL := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING",
		table, strings.Join(cols, ", "), strings.Join(placeholders, ", "))

	tx, err := dst.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	count := 0
	for rows.Next() {
		rawVals := make([]any, len(cols))
		scanPtrs := make([]any, len(cols))
		for i := range rawVals {
			scanPtrs[i] = &rawVals[i]
		}
		if err := rows.Scan(scanPtrs...); err != nil {
			return 0, err
		}
		// Normalize []byte text/json values to string for clean pgx JSONB/TIMESTAMPTZ/TEXT binding
		for i, v := range rawVals {
			if b, ok := v.([]byte); ok {
				rawVals[i] = string(b)
			}
		}
		if _, err := stmt.ExecContext(ctx, rawVals...); err != nil {
			return 0, fmt.Errorf("row %d: %w", count+1, err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

func verifyCount(ctx context.Context, src, dst *sql.DB, table string) error {
	var srcCount, dstCount int64
	if err := src.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&srcCount); err != nil {
		return err
	}
	if err := dst.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&dstCount); err != nil {
		return err
	}
	if srcCount != dstCount {
		return fmt.Errorf("row count mismatch on %s: sqlite=%d postgres=%d", table, srcCount, dstCount)
	}
	return nil
}
