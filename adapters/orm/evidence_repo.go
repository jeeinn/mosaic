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
	_, err := db.Exec(ctx,
		`INSERT INTO run_snapshots (id, organization_id, mission_run_id, workflow_version_id, team_version_id, agent_version_ids_json, plan_snapshot_json, config_snapshot_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, tc.OrganizationID, s.MissionRunID, s.WorkflowVersionID, s.TeamVersionID, s.AgentVersionIDsJSON, s.PlanSnapshotJSON, s.ConfigSnapshotHash, s.CreatedAt.UTC())
	return err
}

func (EvidenceRepository) FindRunSnapshot(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (governance.RunSnapshot, error) {
	row, err := db.SelectOne[snapRow](ctx,
		`SELECT id, organization_id, mission_run_id, workflow_version_id, team_version_id, agent_version_ids_json, plan_snapshot_json, config_snapshot_hash, created_at
		 FROM run_snapshots WHERE organization_id = ? AND mission_run_id = ?`, tc.OrganizationID, missionRunID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return governance.RunSnapshot{}, shared.ErrNotFound
		}
		return governance.RunSnapshot{}, err
	}
	return governance.RunSnapshot{
		ID:                  row.ID,
		OrganizationID:      row.OrganizationID,
		MissionRunID:        row.MissionRunID,
		WorkflowVersionID:   row.WorkflowVersionID,
		TeamVersionID:       row.TeamVersionID,
		AgentVersionIDsJSON: row.AgentVersionIDsJSON,
		PlanSnapshotJSON:    row.PlanSnapshotJSON,
		ConfigSnapshotHash:  row.ConfigSnapshotHash,
		CreatedAt:           row.CreatedAt.UTC(),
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
	_, err := db.Exec(ctx,
		`INSERT INTO evidence_ledger (id, organization_id, mission_run_id, seq, record_type, record_id, payload_json, payload_hash, prev_chain_hash, chain_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, tc.OrganizationID, e.MissionRunID, e.Seq, string(e.RecordType), e.RecordID, e.PayloadJSON, e.PayloadHash, e.PrevChainHash, e.ChainHash, e.CreatedAt.UTC())
	return err
}

func (EvidenceRepository) ListEvidenceByRun(ctx context.Context, tc tenancy.TenantContext, missionRunID string) ([]governance.EvidenceEntry, error) {
	rows, err := db.Select[evidenceRow](ctx,
		`SELECT id, organization_id, mission_run_id, seq, record_type, record_id, payload_json, payload_hash, prev_chain_hash, chain_hash, created_at
		 FROM evidence_ledger WHERE organization_id = ? AND mission_run_id = ? ORDER BY seq ASC`, tc.OrganizationID, missionRunID)
	if err != nil {
		return nil, err
	}
	out := make([]governance.EvidenceEntry, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (EvidenceRepository) LatestEvidence(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (governance.EvidenceEntry, bool, error) {
	row, err := db.SelectOne[evidenceRow](ctx,
		`SELECT id, organization_id, mission_run_id, seq, record_type, record_id, payload_json, payload_hash, prev_chain_hash, chain_hash, created_at
		 FROM evidence_ledger WHERE organization_id = ? AND mission_run_id = ? ORDER BY seq DESC LIMIT 1`, tc.OrganizationID, missionRunID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return governance.EvidenceEntry{}, false, nil
		}
		return governance.EvidenceEntry{}, false, err
	}
	return row.toDomain(), true, nil
}
