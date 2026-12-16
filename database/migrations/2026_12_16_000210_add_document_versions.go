package migrations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
	"mosaic/domain/shared"
)

// addDocumentVersions implements V1.8 T1: documents become archiveable heads and every
// document snapshot is stored in the append-only document_versions table.
func addDocumentVersions(ctx context.Context) error {
	ts := migrationadapter.TimestampType(ctx)
	alter := fmt.Sprintf(`ALTER TABLE documents ADD COLUMN archived_at %s`, ts)
	if db.From(ctx).Dialect() == db.Postgres {
		alter = fmt.Sprintf(`ALTER TABLE documents ADD COLUMN IF NOT EXISTS archived_at %s`, ts)
	}
	if _, err := db.Exec(ctx, alter); err != nil {
		return fmt.Errorf("documents archived_at: %w", err)
	}

	stmts := []string{
		fmt.Sprintf(`CREATE TABLE document_versions (
			id TEXT PRIMARY KEY,
			organization_id TEXT NOT NULL,
			document_id TEXT NOT NULL,
			project_id TEXT NOT NULL,
			version_number INTEGER NOT NULL,
			title TEXT NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			content_sha256 TEXT NOT NULL,
			created_by_user_id TEXT NOT NULL DEFAULT '',
			created_at %s NOT NULL,
			UNIQUE (organization_id, id),
			UNIQUE (organization_id, document_id, version_number),
			FOREIGN KEY (organization_id, document_id) REFERENCES documents (organization_id, id)
		)`, ts),
		`CREATE INDEX idx_document_versions_org_doc ON document_versions (organization_id, document_id, version_number)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("document_versions table: %w", err)
		}
	}

	// Backfill existing documents as version 1 (DOMAIN-MODEL §6.1b).
	type legacyDoc struct {
		ID             string    `db:"id"`
		OrganizationID string    `db:"organization_id"`
		ProjectID      string    `db:"project_id"`
		Title          string    `db:"title"`
		Content        string    `db:"content"`
		CreatedAt      time.Time `db:"created_at"`
	}
	rows, err := db.Select[legacyDoc](ctx,
		`SELECT d.id, d.organization_id, d.project_id, d.title, d.content, d.created_at
		 FROM documents d
		 WHERE NOT EXISTS (
			SELECT 1 FROM document_versions v
			WHERE v.organization_id = d.organization_id AND v.document_id = d.id
		 )`)
	if err != nil {
		return fmt.Errorf("document_versions backfill select: %w", err)
	}
	for _, row := range rows {
		sum := sha256.Sum256([]byte(row.Content))
		if _, err := db.Exec(ctx,
			`INSERT INTO document_versions (
				id, organization_id, document_id, project_id, version_number, title, content, content_sha256, created_by_user_id, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			shared.NewID(shared.PrefixDocumentVersion), row.OrganizationID, row.ID, row.ProjectID, 1,
			row.Title, row.Content, hex.EncodeToString(sum[:]), "", row.CreatedAt.UTC(),
		); err != nil {
			return fmt.Errorf("document_versions backfill insert: %w", err)
		}
	}

	return migrationadapter.CreateAppendOnlyTriggers(ctx, "document_versions")
}
