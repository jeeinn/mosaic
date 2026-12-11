package migrations

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
)

func createProjectReposTable(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	stmt := fmt.Sprintf(`CREATE TABLE project_repos (
		id TEXT PRIMARY KEY,
		organization_id TEXT NOT NULL,
		project_id TEXT NOT NULL,
		clone_url TEXT NOT NULL,
		created_at %s NOT NULL,
		UNIQUE (organization_id, id),
		UNIQUE (organization_id, project_id, clone_url),
		FOREIGN KEY (organization_id, project_id) REFERENCES projects (organization_id, id)
	)`, ts)
	if _, err := db.Exec(ctx, stmt); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `CREATE INDEX idx_project_repos_project ON project_repos (organization_id, project_id)`)
	return err
}
