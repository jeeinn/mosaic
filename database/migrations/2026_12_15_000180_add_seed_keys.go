package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

func addSeedKeys(ctx context.Context) error {
	tables := []string{"agents", "teams", "workflow_templates"}
	for _, table := range tables {
		stmt := fmt.Sprintf(`ALTER TABLE %s ADD COLUMN seed_key TEXT`, table)
		if db.From(ctx).Dialect() == db.Postgres {
			stmt = fmt.Sprintf(`ALTER TABLE %s ADD COLUMN IF NOT EXISTS seed_key TEXT`, table)
		}
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("add %s.seed_key: %w", table, err)
		}
		idx := fmt.Sprintf(
			`CREATE UNIQUE INDEX IF NOT EXISTS idx_%s_seed_key ON %s (organization_id, seed_key) WHERE seed_key IS NOT NULL`,
			table, table,
		)
		if _, err := db.Exec(ctx, idx); err != nil {
			return fmt.Errorf("create %s seed_key index: %w", table, err)
		}
	}
	return nil
}
