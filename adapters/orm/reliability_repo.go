package orm

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go.laravel.com/db"

	"mosaic/domain/governance"
	"mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

// --- ApprovalRepository ---

type ApprovalRepository struct{}

var _ mission.ApprovalRepository = ApprovalRepository{}

type approvalRow struct {
	ID              string     `db:"id"`
	OrganizationID  string     `db:"organization_id"`
	MissionRunID    string     `db:"mission_run_id"`
	WorkItemID      string     `db:"work_item_id"`
	StageName       string     `db:"stage_name"`
	WorkflowToken   string     `db:"workflow_token"`
	IsFinalGate     int64      `db:"is_final_gate"`
	Status          string     `db:"status"`
	RequestedReason string     `db:"requested_reason"`
	DecidedByUserID string     `db:"decided_by_user_id"`
	DecisionNote    string     `db:"decision_note"`
	SnapshotHash    string     `db:"snapshot_hash"`
	PayloadHash     string     `db:"payload_hash"`
	SealedAt        *time.Time `db:"sealed_at"`
	CreatedAt       time.Time  `db:"created_at"`
	UpdatedAt       time.Time  `db:"updated_at"`
}

func (r approvalRow) toDomain() mission.Approval {
	return mission.Approval{
		ID:              r.ID,
		OrganizationID:  r.OrganizationID,
		MissionRunID:    r.MissionRunID,
		WorkItemID:      r.WorkItemID,
		StageName:       r.StageName,
		WorkflowToken:   r.WorkflowToken,
		IsFinalGate:     r.IsFinalGate == 1,
		Status:          mission.ApprovalStatus(r.Status),
		RequestedReason: r.RequestedReason,
		DecidedByUserID: r.DecidedByUserID,
		DecisionNote:    r.DecisionNote,
		SnapshotHash:    r.SnapshotHash,
		PayloadHash:     r.PayloadHash,
		SealedAt:        r.SealedAt,
		CreatedAt:       r.CreatedAt.UTC(),
		UpdatedAt:       r.UpdatedAt.UTC(),
	}
}

func (ApprovalRepository) Create(ctx context.Context, tc tenancy.TenantContext, a mission.Approval) error {
	if a.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	finalFlag := int64(0)
	if a.IsFinalGate {
		finalFlag = 1
	}
	_, err := db.Exec(ctx,
		`INSERT INTO approvals (id, organization_id, mission_run_id, work_item_id, stage_name, workflow_token, is_final_gate, status, requested_reason, decided_by_user_id, decision_note, snapshot_hash, payload_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, tc.OrganizationID, a.MissionRunID, a.WorkItemID, a.StageName, a.WorkflowToken, finalFlag, string(a.Status), a.RequestedReason, a.DecidedByUserID, a.DecisionNote, a.SnapshotHash, a.PayloadHash, a.CreatedAt.UTC(), a.UpdatedAt.UTC())
	return err
}

func (ApprovalRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, approvalID string) (mission.Approval, error) {
	row, err := db.SelectOne[approvalRow](ctx,
		`SELECT id, organization_id, mission_run_id, work_item_id, stage_name, workflow_token, is_final_gate, status, requested_reason, decided_by_user_id, decision_note, snapshot_hash, payload_hash, sealed_at, created_at, updated_at
		 FROM approvals WHERE organization_id = ? AND id = ?`, tc.OrganizationID, approvalID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.Approval{}, shared.ErrNotFound
		}
		return mission.Approval{}, err
	}
	return row.toDomain(), nil
}

func (ApprovalRepository) ListByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]mission.Approval, error) {
	rows, err := db.Select[approvalRow](ctx,
		`SELECT id, organization_id, mission_run_id, work_item_id, stage_name, workflow_token, is_final_gate, status, requested_reason, decided_by_user_id, decision_note, snapshot_hash, payload_hash, sealed_at, created_at, updated_at
		 FROM approvals WHERE organization_id = ? AND mission_run_id = ? ORDER BY id ASC`, tc.OrganizationID, runID)
	if err != nil {
		return nil, err
	}
	out := make([]mission.Approval, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (ApprovalRepository) ListPending(ctx context.Context, tc tenancy.TenantContext) ([]mission.Approval, error) {
	rows, err := db.Select[approvalRow](ctx,
		`SELECT id, organization_id, mission_run_id, work_item_id, stage_name, workflow_token, is_final_gate, status, requested_reason, decided_by_user_id, decision_note, snapshot_hash, payload_hash, sealed_at, created_at, updated_at
		 FROM approvals WHERE organization_id = ? AND status = ? ORDER BY id DESC`, tc.OrganizationID, string(mission.ApprovalPending))
	if err != nil {
		return nil, err
	}
	out := make([]mission.Approval, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (ApprovalRepository) SealDecision(ctx context.Context, tc tenancy.TenantContext, a mission.Approval) error {
	if err := mission.ValidateApprovalTransition(mission.ApprovalPending, a.Status); err != nil {
		return err
	}
	sealed := a.UpdatedAt.UTC()
	if a.SealedAt != nil {
		sealed = a.SealedAt.UTC()
	}
	res, err := db.Exec(ctx,
		`UPDATE approvals
		 SET status = ?, decided_by_user_id = ?, decision_note = ?, payload_hash = ?, sealed_at = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		string(a.Status), a.DecidedByUserID, a.DecisionNote, a.PayloadHash, sealed, a.UpdatedAt.UTC(), tc.OrganizationID, a.ID, string(mission.ApprovalPending))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

// --- LeaseRepository ---

type LeaseRepository struct{}

var _ mission.LeaseRepository = LeaseRepository{}

type leaseRow struct {
	WorkItemID     string    `db:"work_item_id"`
	OrganizationID string    `db:"organization_id"`
	MissionRunID   string    `db:"mission_run_id"`
	ExecutionID    string    `db:"execution_id"`
	LeaseOwner     string    `db:"lease_owner"`
	LeaseExpiresAt time.Time `db:"lease_expires_at"`
	HeartbeatAt    time.Time `db:"heartbeat_at"`
	AttemptNumber  int64     `db:"attempt_number"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

func (LeaseRepository) AcquireOrReclaim(ctx context.Context, tc tenancy.TenantContext, l mission.ExecutionLease, now time.Time) (bool, int, error) {
	utcNow := now.UTC()
	// 1. Try reclaiming an expired lease via CAS update
	res, err := db.Exec(ctx,
		`UPDATE execution_leases
		 SET execution_id = ?, lease_owner = ?, lease_expires_at = ?, heartbeat_at = ?, attempt_number = attempt_number + 1, updated_at = ?
		 WHERE organization_id = ? AND work_item_id = ? AND lease_expires_at <= ?`,
		l.ExecutionID, l.LeaseOwner, l.LeaseExpiresAt.UTC(), utcNow, utcNow, tc.OrganizationID, l.WorkItemID, utcNow)
	if err != nil {
		return false, 0, err
	}
	if aff, _ := res.RowsAffected(); aff == 1 {
		row, err := db.SelectOne[leaseRow](ctx,
			`SELECT work_item_id, organization_id, mission_run_id, execution_id, lease_owner, lease_expires_at, heartbeat_at, attempt_number, created_at, updated_at
			 FROM execution_leases WHERE organization_id = ? AND work_item_id = ?`, tc.OrganizationID, l.WorkItemID)
		if err != nil {
			return true, 2, nil
		}
		return true, int(row.AttemptNumber), nil
	}

	// 2. Otherwise insert new lease (PK collision means another live Worker holds a valid unexpired lease!)
	_, err = db.Exec(ctx,
		`INSERT INTO execution_leases (work_item_id, organization_id, mission_run_id, execution_id, lease_owner, lease_expires_at, heartbeat_at, attempt_number, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.WorkItemID, tc.OrganizationID, l.MissionRunID, l.ExecutionID, l.LeaseOwner, l.LeaseExpiresAt.UTC(), utcNow, 1, utcNow, utcNow)
	if err != nil {
		if db.FailureOf(err) == db.UniqueViolation {
			return false, 0, nil
		}
		return false, 0, err
	}
	return true, 1, nil
}

func (LeaseRepository) Release(ctx context.Context, tc tenancy.TenantContext, workItemID, owner string) error {
	_, err := db.Exec(ctx,
		`DELETE FROM execution_leases WHERE organization_id = ? AND work_item_id = ? AND lease_owner = ?`,
		tc.OrganizationID, workItemID, owner)
	return err
}

func (LeaseRepository) ListExpired(ctx context.Context, tc tenancy.TenantContext, now time.Time) ([]mission.ExecutionLease, error) {
	rows, err := db.Select[leaseRow](ctx,
		`SELECT work_item_id, organization_id, mission_run_id, execution_id, lease_owner, lease_expires_at, heartbeat_at, attempt_number, created_at, updated_at
		 FROM execution_leases WHERE organization_id = ? AND lease_expires_at <= ? ORDER BY lease_expires_at ASC`,
		tc.OrganizationID, now.UTC())
	if err != nil {
		return nil, err
	}
	out := make([]mission.ExecutionLease, 0, len(rows))
	for _, r := range rows {
		out = append(out, mission.ExecutionLease{
			WorkItemID:     r.WorkItemID,
			OrganizationID: r.OrganizationID,
			MissionRunID:   r.MissionRunID,
			ExecutionID:    r.ExecutionID,
			LeaseOwner:     r.LeaseOwner,
			LeaseExpiresAt: r.LeaseExpiresAt.UTC(),
			HeartbeatAt:    r.HeartbeatAt.UTC(),
			AttemptNumber:  int(r.AttemptNumber),
			CreatedAt:      r.CreatedAt.UTC(),
			UpdatedAt:      r.UpdatedAt.UTC(),
		})
	}
	return out, nil
}

// --- SideEffectRepository ---

type SideEffectRepository struct{}

var _ mission.SideEffectRepository = SideEffectRepository{}

type sideEffectRow struct {
	OrganizationID string    `db:"organization_id"`
	IdempotencyKey string    `db:"idempotency_key"`
	MissionRunID   string    `db:"mission_run_id"`
	ExecutionID    string    `db:"execution_id"`
	ToolName       string    `db:"tool_name"`
	Status         string    `db:"status"`
	OutputText     string    `db:"output_text"`
	CreatedAt      time.Time `db:"created_at"`
}

func (SideEffectRepository) Find(ctx context.Context, orgID, idempotencyKey string) (mission.SideEffectRecord, bool, error) {
	row, err := db.SelectOne[sideEffectRow](ctx,
		`SELECT organization_id, idempotency_key, mission_run_id, execution_id, tool_name, status, output_text, created_at
		 FROM side_effect_records WHERE organization_id = ? AND idempotency_key = ?`, orgID, idempotencyKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.SideEffectRecord{}, false, nil
		}
		return mission.SideEffectRecord{}, false, err
	}
	return mission.SideEffectRecord{
		OrganizationID: row.OrganizationID,
		IdempotencyKey: row.IdempotencyKey,
		MissionRunID:   row.MissionRunID,
		ExecutionID:    row.ExecutionID,
		ToolName:       row.ToolName,
		Status:         row.Status,
		OutputText:     row.OutputText,
		CreatedAt:      row.CreatedAt.UTC(),
	}, true, nil
}

func (SideEffectRepository) Record(ctx context.Context, rec mission.SideEffectRecord) error {
	_, err := db.Exec(ctx,
		`INSERT INTO side_effect_records (organization_id, idempotency_key, mission_run_id, execution_id, tool_name, status, output_text, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.OrganizationID, rec.IdempotencyKey, rec.MissionRunID, rec.ExecutionID, rec.ToolName, rec.Status, rec.OutputText, rec.CreatedAt.UTC())
	if err != nil && db.FailureOf(err) == db.UniqueViolation {
		return nil
	}
	return err
}

// --- QuotaRepository ---

type QuotaRepository struct{}

var _ governance.QuotaRepository = QuotaRepository{}

type quotaRow struct {
	ID                     string    `db:"id"`
	OrganizationID         string    `db:"organization_id"`
	MaxMissionCostMicroUSD int64     `db:"max_mission_cost_micro_usd"`
	DailyModelCalls        int64     `db:"daily_model_calls"`
	MaxConcurrentMissions  int64     `db:"max_concurrent_missions"`
	UpdatedAt              time.Time `db:"updated_at"`
}

func (QuotaRepository) GetOrDefault(ctx context.Context, tc tenancy.TenantContext, now time.Time) (governance.Quota, error) {
	row, err := db.SelectOne[quotaRow](ctx,
		`SELECT id, organization_id, max_mission_cost_micro_usd, daily_model_calls, max_concurrent_missions, updated_at
		 FROM quotas WHERE organization_id = ?`, tc.OrganizationID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return governance.DefaultQuota(tc.OrganizationID, now), nil
		}
		return governance.Quota{}, err
	}
	return governance.Quota{
		ID:                     row.ID,
		OrganizationID:         row.OrganizationID,
		MaxMissionCostMicroUSD: row.MaxMissionCostMicroUSD,
		DailyModelCalls:        row.DailyModelCalls,
		MaxConcurrentMissions:  row.MaxConcurrentMissions,
		UpdatedAt:              row.UpdatedAt.UTC(),
	}, nil
}

func (QuotaRepository) Upsert(ctx context.Context, tc tenancy.TenantContext, q governance.Quota) error {
	if q.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	res, err := db.Exec(ctx,
		`UPDATE quotas SET max_mission_cost_micro_usd = ?, daily_model_calls = ?, max_concurrent_missions = ?, updated_at = ?
		 WHERE organization_id = ?`,
		q.MaxMissionCostMicroUSD, q.DailyModelCalls, q.MaxConcurrentMissions, q.UpdatedAt.UTC(), tc.OrganizationID)
	if err != nil {
		return err
	}
	if aff, _ := res.RowsAffected(); aff > 0 {
		return nil
	}
	_, err = db.Exec(ctx,
		`INSERT INTO quotas (id, organization_id, max_mission_cost_micro_usd, daily_model_calls, max_concurrent_missions, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		q.ID, tc.OrganizationID, q.MaxMissionCostMicroUSD, q.DailyModelCalls, q.MaxConcurrentMissions, q.UpdatedAt.UTC())
	return err
}

func (QuotaRepository) MeasureUsage(ctx context.Context, tc tenancy.TenantContext, missionRunID string, dayStartUTC time.Time) (governance.QuotaUsageSnapshot, error) {
	dailyCalls, err := db.SelectOne[int64](ctx,
		`SELECT COUNT(*) FROM usage_records WHERE organization_id = ? AND created_at >= ?`,
		tc.OrganizationID, dayStartUTC.UTC())
	if err != nil {
		return governance.QuotaUsageSnapshot{}, err
	}
	activeMissions, err := db.SelectOne[int64](ctx,
		`SELECT COUNT(*) FROM missions WHERE organization_id = ? AND status IN ('running', 'waiting_approval')`,
		tc.OrganizationID)
	if err != nil {
		return governance.QuotaUsageSnapshot{}, err
	}
	var runCost int64
	if missionRunID != "" {
		runCost, err = db.SelectOne[int64](ctx,
			`SELECT COALESCE(SUM(cost_micro_usd), 0) FROM usage_records WHERE organization_id = ? AND mission_run_id = ?`,
			tc.OrganizationID, missionRunID)
		if err != nil {
			return governance.QuotaUsageSnapshot{}, err
		}
	}
	return governance.QuotaUsageSnapshot{
		DailyModelCalls:     dailyCalls,
		ActiveMissions:      activeMissions,
		MissionRunCostMicro: runCost,
	}, nil
}

// --- IntegrityCheckRepository ---

type IntegrityCheckRepository struct{}

var _ governance.IntegrityCheckRepository = IntegrityCheckRepository{}

func (IntegrityCheckRepository) ListRunIDsBatch(ctx context.Context, tc tenancy.TenantContext, afterID string, limit int) ([]string, error) {
	ctx = IntegrityReadContext(ctx)
	type idRow struct {
		ID string `db:"id"`
	}
	var (
		rows []idRow
		err  error
	)
	if afterID != "" {
		rows, err = db.Select[idRow](ctx,
			`SELECT id FROM mission_runs WHERE organization_id = ? AND id > ? ORDER BY id ASC LIMIT ?`,
			tc.OrganizationID, afterID, limit)
	} else {
		rows, err = db.Select[idRow](ctx,
			`SELECT id FROM mission_runs WHERE organization_id = ? ORDER BY id ASC LIMIT ?`,
			tc.OrganizationID, limit)
	}
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out, nil
}

type checkRunRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	Status         string    `db:"status"`
	CheckedRuns    int64     `db:"checked_runs"`
	VerifiedRuns   int64     `db:"verified_runs"`
	TamperedRuns   int64     `db:"tampered_runs"`
	BatchSize      int64     `db:"batch_size"`
	SleepMS        int64     `db:"sleep_ms"`
	MaxDurationMS  int64     `db:"max_duration_ms"`
	ScanCursor     string    `db:"scan_cursor"`
	IssuesJSON     string    `db:"issues_json"`
	StartedAt      time.Time `db:"started_at"`
	FinishedAt     time.Time `db:"finished_at"`
	CreatedAt      time.Time `db:"created_at"`
}

// SaveCheckRun upserts by id: the Worker persists progress after every batch, so the row is seen
// as `running` with live counters while the sweep continues (ARCHITECTURE.md §7.2).
func (IntegrityCheckRepository) SaveCheckRun(ctx context.Context, tc tenancy.TenantContext, r governance.IntegrityCheckRun) error {
	if r.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO integrity_check_runs (id, organization_id, status, checked_runs, verified_runs, tampered_runs, batch_size, sleep_ms, max_duration_ms, scan_cursor, issues_json, started_at, finished_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT (id) DO UPDATE SET
			status = excluded.status,
			checked_runs = excluded.checked_runs,
			verified_runs = excluded.verified_runs,
			tampered_runs = excluded.tampered_runs,
			max_duration_ms = excluded.max_duration_ms,
			scan_cursor = excluded.scan_cursor,
			issues_json = excluded.issues_json,
			finished_at = excluded.finished_at`,
		r.ID, tc.OrganizationID, r.Status, r.CheckedRuns, r.VerifiedRuns, r.TamperedRuns, r.BatchSize, r.SleepMS, r.MaxDurationMS, r.ScanCursor, r.IssuesJSON, r.StartedAt.UTC(), r.FinishedAt.UTC(), r.CreatedAt.UTC())
	return err
}

func (IntegrityCheckRepository) FindCheckRun(ctx context.Context, tc tenancy.TenantContext, id string) (governance.IntegrityCheckRun, error) {
	rows, err := db.Select[checkRunRow](ctx,
		`SELECT id, organization_id, status, checked_runs, verified_runs, tampered_runs, batch_size, sleep_ms, max_duration_ms, scan_cursor, issues_json, started_at, finished_at, created_at
		 FROM integrity_check_runs WHERE organization_id = ? AND id = ?`, tc.OrganizationID, id)
	if err != nil {
		return governance.IntegrityCheckRun{}, err
	}
	if len(rows) == 0 {
		return governance.IntegrityCheckRun{}, shared.ErrNotFound
	}
	return toCheckRun(rows[0]), nil
}

func toCheckRun(r checkRunRow) governance.IntegrityCheckRun {
	return governance.IntegrityCheckRun{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		Status:         r.Status,
		CheckedRuns:    int(r.CheckedRuns),
		VerifiedRuns:   int(r.VerifiedRuns),
		TamperedRuns:   int(r.TamperedRuns),
		BatchSize:      int(r.BatchSize),
		SleepMS:        int(r.SleepMS),
		MaxDurationMS:  int(r.MaxDurationMS),
		ScanCursor:     r.ScanCursor,
		IssuesJSON:     r.IssuesJSON,
		StartedAt:      r.StartedAt.UTC(),
		FinishedAt:     r.FinishedAt.UTC(),
		CreatedAt:      r.CreatedAt.UTC(),
	}
}

func (IntegrityCheckRepository) ListCheckRuns(ctx context.Context, tc tenancy.TenantContext, limit int) ([]governance.IntegrityCheckRun, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := db.Select[checkRunRow](ctx,
		`SELECT id, organization_id, status, checked_runs, verified_runs, tampered_runs, batch_size, sleep_ms, max_duration_ms, scan_cursor, issues_json, started_at, finished_at, created_at
		 FROM integrity_check_runs WHERE organization_id = ? ORDER BY id DESC LIMIT ?`, tc.OrganizationID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]governance.IntegrityCheckRun, 0, len(rows))
	for _, r := range rows {
		out = append(out, toCheckRun(r))
	}
	return out, nil
}
