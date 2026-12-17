package orm

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"go.laravel.com/db"

	dommsn "mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type ContextRepository struct{}

func (ContextRepository) HasRun(ctx context.Context, tc tenancy.TenantContext, missionID string) (bool, error) {
	n, err := db.SelectOne[int64](ctx,
		`SELECT COUNT(*) FROM mission_runs WHERE organization_id = ? AND mission_id = ?`,
		tc.OrganizationID, missionID)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// HasAnyRelation reports whether the mission participates in derived_from either way;
// moving either side across projects would break the same-project rule (DOMAIN-MODEL §6.1a).
func (ContextRepository) HasAnyRelation(ctx context.Context, tc tenancy.TenantContext, missionID string) (bool, error) {
	n, err := db.SelectOne[int64](ctx,
		`SELECT COUNT(*) FROM mission_relationships
		 WHERE organization_id = ? AND (source_mission_id = ? OR target_mission_id = ?)`,
		tc.OrganizationID, missionID, missionID)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// HasDerivedChildren reports whether other missions derived FROM this one (parent side),
// so the UI can hide the reassign control the same way the server refuses it.
func (ContextRepository) HasDerivedChildren(ctx context.Context, tc tenancy.TenantContext, missionID string) (bool, error) {
	n, err := db.SelectOne[int64](ctx,
		`SELECT COUNT(*) FROM mission_relationships
		 WHERE organization_id = ? AND source_mission_id = ? AND relation_type = ?`,
		tc.OrganizationID, missionID, dommsn.RelationDerivedFrom)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (ContextRepository) ListRefs(ctx context.Context, tc tenancy.TenantContext, missionID string) ([]dommsn.ContextRef, error) {
	rows, err := db.Select[contextRefRow](ctx,
		`SELECT id, organization_id, mission_id, source_type, source_id, source_hash, usage, created_by_user_id, created_at
		 FROM mission_context_refs
		 WHERE organization_id = ? AND mission_id = ?
		 ORDER BY created_at, id`, tc.OrganizationID, missionID)
	if err != nil {
		return nil, err
	}
	out := make([]dommsn.ContextRef, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (ContextRepository) InsertRef(ctx context.Context, tc tenancy.TenantContext, ref dommsn.ContextRef) error {
	_, err := db.Exec(ctx,
		`INSERT INTO mission_context_refs (
			id, organization_id, mission_id, source_type, source_id, source_hash, usage, created_by_user_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ref.ID, tc.OrganizationID, ref.MissionID, ref.SourceType, ref.SourceID, ref.SourceHash, ref.Usage, ref.CreatedByUserID, ref.CreatedAt.UTC())
	return err
}

func (ContextRepository) DeleteRef(ctx context.Context, tc tenancy.TenantContext, missionID, refID string) error {
	res, err := db.Exec(ctx,
		`DELETE FROM mission_context_refs WHERE organization_id = ? AND mission_id = ? AND id = ?`,
		tc.OrganizationID, missionID, refID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (ContextRepository) Resolve(ctx context.Context, tc tenancy.TenantContext, projectID, sourceType, sourceID string) (dommsn.ResolvedSource, error) {
	switch sourceType {
	case dommsn.ContextSourceDocument:
		row, err := db.SelectOne[docRow](ctx,
			`SELECT id, organization_id, project_id, title, content, archived_at, created_at, updated_at
			 FROM documents WHERE organization_id = ? AND id = ? AND archived_at IS NULL`, tc.OrganizationID, sourceID)
		if err != nil {
			if isNotFound(err) || errors.Is(err, sql.ErrNoRows) {
				return dommsn.ResolvedSource{}, shared.ErrNotFound
			}
			return dommsn.ResolvedSource{}, err
		}
		if row.ProjectID != projectID {
			return dommsn.ResolvedSource{}, shared.ErrNotFound
		}
		sum := sha256.Sum256([]byte(row.Content))
		return dommsn.ResolvedSource{
			SourceType:    sourceType,
			SourceID:      row.ID,
			Label:         row.Title,
			Content:       row.Content,
			ContentSHA256: hex.EncodeToString(sum[:]),
		}, nil
	case dommsn.ContextSourceArtifact:
		row, err := db.SelectOne[artifactRow](ctx,
			`SELECT id, organization_id, project_id, mission_run_id, execution_id, name, artifact_type, mime_type, storage_path, content_sha256, size_bytes, version, visibility, created_at
			 FROM artifacts WHERE organization_id = ? AND id = ?`, tc.OrganizationID, sourceID)
		if err != nil {
			if isNotFound(err) || errors.Is(err, sql.ErrNoRows) {
				return dommsn.ResolvedSource{}, shared.ErrNotFound
			}
			return dommsn.ResolvedSource{}, err
		}
		if row.ProjectID != projectID {
			return dommsn.ResolvedSource{}, shared.ErrNotFound
		}
		return dommsn.ResolvedSource{
			SourceType:    sourceType,
			SourceID:      row.ID,
			Label:         row.Name,
			ContentSHA256: row.ContentSHA256,
		}, nil
	default:
		return dommsn.ResolvedSource{}, shared.ErrInvalidArgument
	}
}

func (ContextRepository) InsertDerived(ctx context.Context, tc tenancy.TenantContext, id, sourceMissionID, targetMissionID, userID string, at time.Time) error {
	_, err := db.Exec(ctx,
		`INSERT INTO mission_relationships (
			id, organization_id, source_mission_id, target_mission_id, relation_type, created_by_user_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, tc.OrganizationID, sourceMissionID, targetMissionID, dommsn.RelationDerivedFrom, userID, at.UTC())
	return err
}

func (ContextRepository) DeleteDerived(ctx context.Context, tc tenancy.TenantContext, targetMissionID string) error {
	res, err := db.Exec(ctx,
		`DELETE FROM mission_relationships
		 WHERE organization_id = ? AND target_mission_id = ? AND relation_type = ?`,
		tc.OrganizationID, targetMissionID, dommsn.RelationDerivedFrom)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (ContextRepository) FindDerived(ctx context.Context, tc tenancy.TenantContext, targetMissionID string) (dommsn.DerivedFrom, bool, error) {
	row, err := db.SelectOne[derivedRow](ctx,
		`SELECT r.id, r.source_mission_id, m.title
		 FROM mission_relationships r
		 JOIN missions m ON m.organization_id = r.organization_id AND m.id = r.source_mission_id
		 WHERE r.organization_id = ? AND r.target_mission_id = ? AND r.relation_type = ?`,
		tc.OrganizationID, targetMissionID, dommsn.RelationDerivedFrom)
	if err != nil {
		if isNotFound(err) || errors.Is(err, sql.ErrNoRows) {
			return dommsn.DerivedFrom{}, false, nil
		}
		return dommsn.DerivedFrom{}, false, err
	}
	return dommsn.DerivedFrom{ID: row.ID, SourceMissionID: row.SourceMissionID, SourceTitle: row.Title}, true, nil
}

func (ContextRepository) InsertManifest(ctx context.Context, tc tenancy.TenantContext, row dommsn.ContextManifest) error {
	if row.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	return nil
}

func (ContextRepository) insertManifestLegacy(ctx context.Context, tc tenancy.TenantContext, row dommsn.ContextManifest) error {
	_, err := db.Exec(ctx,
		`INSERT INTO run_context_manifests (id, organization_id, mission_run_id, manifest_json, manifest_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		row.ID, tc.OrganizationID, row.MissionRunID, row.ManifestJSON, row.ManifestHash, row.CreatedAt.UTC())
	return err
}

func (ContextRepository) FindManifest(ctx context.Context, tc tenancy.TenantContext, runID string) (dommsn.ContextManifest, bool, error) {
	return dommsn.ContextManifest{}, false, nil
}

func (ContextRepository) findManifestLegacy(ctx context.Context, tc tenancy.TenantContext, runID string) (dommsn.ContextManifest, bool, error) {
	row, err := db.SelectOne[manifestRow](ctx,
		`SELECT id, organization_id, mission_run_id, manifest_json, manifest_hash, created_at
		 FROM run_context_manifests WHERE organization_id = ? AND mission_run_id = ?`,
		tc.OrganizationID, runID)
	if err != nil {
		if isNotFound(err) || errors.Is(err, sql.ErrNoRows) {
			return dommsn.ContextManifest{}, false, nil
		}
		return dommsn.ContextManifest{}, false, err
	}
	return dommsn.ContextManifest{
		ID: row.ID, OrganizationID: row.OrganizationID, MissionRunID: row.MissionRunID,
		ManifestJSON: row.ManifestJSON, ManifestHash: row.ManifestHash, CreatedAt: row.CreatedAt.UTC(),
	}, true, nil
}

type contextRefRow struct {
	ID              string    `db:"id"`
	OrganizationID  string    `db:"organization_id"`
	MissionID       string    `db:"mission_id"`
	SourceType      string    `db:"source_type"`
	SourceID        string    `db:"source_id"`
	SourceHash      string    `db:"source_hash"`
	Usage           string    `db:"usage"`
	CreatedByUserID string    `db:"created_by_user_id"`
	CreatedAt       time.Time `db:"created_at"`
}

func (r contextRefRow) toDomain() dommsn.ContextRef {
	return dommsn.ContextRef{
		ID: r.ID, OrganizationID: r.OrganizationID, MissionID: r.MissionID,
		SourceType: r.SourceType, SourceID: r.SourceID, SourceHash: r.SourceHash,
		Usage: r.Usage, CreatedByUserID: r.CreatedByUserID, CreatedAt: r.CreatedAt.UTC(),
	}
}

type derivedRow struct {
	ID              string `db:"id"`
	SourceMissionID string `db:"source_mission_id"`
	Title           string `db:"title"`
}

type manifestRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	MissionRunID   string    `db:"mission_run_id"`
	ManifestJSON   string    `db:"manifest_json"`
	ManifestHash   string    `db:"manifest_hash"`
	CreatedAt      time.Time `db:"created_at"`
}
