package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

func addUserLocale(ctx context.Context) error {
	stmt := `ALTER TABLE users ADD COLUMN locale TEXT NOT NULL DEFAULT 'zh-CN'`
	if db.From(ctx).Dialect() == db.Postgres {
		stmt = `ALTER TABLE users ADD COLUMN IF NOT EXISTS locale TEXT NOT NULL DEFAULT 'zh-CN'`
	}
	if _, err := db.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("add users.locale: %w", err)
	}
	return nil
}
