package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

func addUserTimezone(ctx context.Context) error {
	stmt := `ALTER TABLE users ADD COLUMN timezone TEXT NOT NULL DEFAULT 'UTC'`
	if db.From(ctx).Dialect() == db.Postgres {
		stmt = `ALTER TABLE users ADD COLUMN IF NOT EXISTS timezone TEXT NOT NULL DEFAULT 'UTC'`
	}
	if _, err := db.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("add users.timezone: %w", err)
	}
	return nil
}
