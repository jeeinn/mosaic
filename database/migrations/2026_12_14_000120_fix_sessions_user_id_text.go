package migrations

import (
	"context"

	"go.laravel.com/db"
)

// fixSessionsUserIDText aligns framework sessions.user_id with Mosaic's usr_<ULID>
// text primary keys. Laravel Go session.CreateTable uses bigint on PostgreSQL,
// which rejects register/login (audit P0-1 / DOMAIN-MODEL §7.2 ban 7).
func fixSessionsUserIDText(ctx context.Context) error {
	if db.From(ctx).Dialect() != db.Postgres {
		return nil
	}
	_, err := db.Exec(ctx,
		`ALTER TABLE sessions ALTER COLUMN user_id TYPE text USING user_id::text`)
	return err
}
