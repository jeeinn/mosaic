package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

func addUserAppearance(ctx context.Context) error {
	stmt := `ALTER TABLE users ADD COLUMN appearance TEXT NOT NULL DEFAULT 'auto'`
	if db.From(ctx).Dialect() == db.Postgres {
		stmt = `ALTER TABLE users ADD COLUMN IF NOT EXISTS appearance TEXT NOT NULL DEFAULT 'auto'`
	}
	if _, err := db.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("add users.appearance: %w", err)
	}
	return nil
}
