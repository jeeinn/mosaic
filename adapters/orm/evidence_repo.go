package orm

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/db"

	"mosaic/domain/governance"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type EvidenceRepository struct{}

var _ governance.EvidenceRepository = EvidenceRepository{}

type snapRow struct {
	ID                  string    `db:"id"`
	OrganizationID      string    `db:"organization_id"`
	MissionRunID        string    `db:"mission_run_id"`
	WorkflowVersionID   string    `db:"workflow_version_id"`
	TeamVersionID       string    `db:"team_version_id"`
	AgentVersionIDsJSON string    `db:"agent_version_ids_json"`
	PlanSnapshotJSON    string    `db:"plan_snapshot_json"`
	ConfigSnapshotHash  string    `db:"config_snapshot_hash"`
	CreatedAt           time.Time `db:"created_at"`
}

func (EvidenceRepository) CreateRunSnapshot(ctx context.Context, tc tenancy.TenantContext, s governance.RunSnapshot) error {
	if s.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	return nil
}

func (EvidenceRepository) FindRunSnapshot(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (governance.RunSnapshot, error) {
	return governance.RunSnapshot{}, shared.ErrNotFound
}

type runSpecRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	MissionRunID   string    `db:"mission_run_id"`
	SpecJSON       string    `db:"spec_json"`
	SpecHash       string    `db:"spec_hash"`
	CreatedAt      time.Time `db:"created_at"`
}

func (EvidenceRepository) CreateRunSpec(ctx context.Context, tc tenancy.TenantContext, s governance.RunSpec) error {
	if s.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO run_specs (id, organization_id, mission_run_id, spec_json, spec_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		s.ID, tc.OrganizationID, s.MissionRunID, s.SpecJSON, s.SpecHash, s.CreatedAt.UTC())
	return err
}

func (EvidenceRepository) FindRunSpec(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (governance.RunSpec, error) {
	row, err := db.SelectOne[runSpecRow](ctx,
		`SELECT id, organization_id, mission_run_id, spec_json, spec_hash, created_at
		 FROM run_specs WHERE organization_id = ? AND mission_run_id = ?`, tc.OrganizationID, missionRunID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return governance.RunSpec{}, shared.ErrNotFound
		}
		return governance.RunSpec{}, err
	}
	return governance.RunSpec{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		MissionRunID:   row.MissionRunID,
		SpecJSON:       row.SpecJSON,
		SpecHash:       row.SpecHash,
		CreatedAt:      row.CreatedAt.UTC(),
	}, nil
}

type evidenceRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	MissionRunID   string    `db:"mission_run_id"`
	Seq            int64     `db:"seq"`
	RecordType     string    `db:"record_type"`
	RecordID       string    `db:"record_id"`
	PayloadJSON    string    `db:"payload_json"`
	PayloadHash    string    `db:"payload_hash"`
	PrevChainHash  string    `db:"prev_chain_hash"`
	ChainHash      string    `db:"chain_hash"`
	CreatedAt      time.Time `db:"created_at"`
}

func (r evidenceRow) toDomain() governance.EvidenceEntry {
	return governance.EvidenceEntry{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		MissionRunID:   r.MissionRunID,
		Seq:            int(r.Seq),
		RecordType:     governance.EvidenceRecordType(r.RecordType),
		RecordID:       r.RecordID,
		PayloadJSON:    r.PayloadJSON,
		PayloadHash:    r.PayloadHash,
		PrevChainHash:  r.PrevChainHash,
		ChainHash:      r.ChainHash,
		CreatedAt:      r.CreatedAt.UTC(),
	}
}

func (EvidenceRepository) AppendEvidence(ctx context.Context, tc tenancy.TenantContext, e governance.EvidenceEntry) error {
	if e.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	return nil
}

func (EvidenceRepository) ListEvidenceByRun(ctx context.Context, tc tenancy.TenantContext, missionRunID string) ([]governance.EvidenceEntry, error) {
	return []governance.EvidenceEntry{}, nil
}

func (EvidenceRepository) LatestEvidence(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (governance.EvidenceEntry, bool, error) {
	return governance.EvidenceEntry{}, false, nil
}
