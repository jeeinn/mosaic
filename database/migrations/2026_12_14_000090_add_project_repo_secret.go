package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addProjectRepoSecret(ctx context.Context) error {
	_, err := db.Exec(ctx,
		`ALTER TABLE project_repos ADD COLUMN secret_id TEXT NOT NULL DEFAULT ''`)
	return err
}
