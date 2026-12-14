package migrations

import (
	"context"

	"go.laravel.com/db"
)

func addAgentVersionModelProvider(ctx context.Context) error {
	_, err := db.Exec(ctx,
		`ALTER TABLE agent_versions ADD COLUMN model_provider_id TEXT NOT NULL DEFAULT ''`)
	return err
}
