package governance

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

// Quota controls per-organization cost and execution limits (PRD.md §6.5, AC-10).
type Quota struct {
	ID                     string    `json:"id"`
	OrganizationID         string    `json:"organization_id"`
	MaxMissionCostMicroUSD int64     `json:"max_mission_cost_micro_usd"`
	DailyModelCalls        int64     `json:"daily_model_calls"`
	MaxConcurrentMissions  int64     `json:"max_concurrent_missions"`
	UpdatedAt              time.Time `json:"updated_at"`
}

func DefaultQuota(orgID string, now time.Time) Quota {
	return Quota{
		OrganizationID:         orgID,
		MaxMissionCostMicroUSD: 50_000_000, // $50.00 in micro-USD
		DailyModelCalls:        1000,
		MaxConcurrentMissions:  5,
		UpdatedAt:              now,
	}
}

// Integrity inspection states (ARCHITECTURE.md §7.2, V1.5-S3).
const (
	CheckStatusQueued    = "queued"
	CheckStatusRunning   = "running"
	CheckStatusCompleted = "completed"
	CheckStatusTampered  = "tampered"
	CheckStatusFailed    = "failed"
	CheckStatusAborted   = "aborted"
)

// Inspection limits: a sweep is a background Job with a hard wall-clock budget so a large
// organization can never pin an executor (audit P1-7).
const (
	DefaultInspectionMaxDurationMS = 300_000
	MaxInspectionMaxDurationMS     = 1_800_000
)

// IsTerminal reports whether the sweep stopped and will not make further progress.
func (r IntegrityCheckRun) IsTerminal() bool {
	switch r.Status {
	case CheckStatusCompleted, CheckStatusTampered, CheckStatusFailed, CheckStatusAborted:
		return true
	}
	return false
}

// IntegrityCheckRun records one rate-limited read-only inspection sweep (ARCHITECTURE.md §7.2).
// Rows are created as `queued` by the API and updated in place by the Worker.
type IntegrityCheckRun struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Status         string    `json:"status"` // queued | running | completed | tampered | failed | aborted
	CheckedRuns    int       `json:"checked_runs"`
	VerifiedRuns   int       `json:"verified_runs"`
	TamperedRuns   int       `json:"tampered_runs"`
	BatchSize      int       `json:"batch_size"`
	SleepMS        int       `json:"sleep_ms"`
	MaxDurationMS  int       `json:"max_duration_ms"`
	ScanCursor     string    `json:"scan_cursor"`
	IssuesJSON     string    `json:"issues_json"`
	StartedAt      time.Time `json:"started_at"`
	FinishedAt     time.Time `json:"finished_at"`
	CreatedAt      time.Time `json:"created_at"`
}

type QuotaUsageSnapshot struct {
	DailyModelCalls     int64
	ActiveMissions      int64
	MissionRunCostMicro int64
}

type QuotaRepository interface {
	GetOrDefault(ctx context.Context, tc tenancy.TenantContext, now time.Time) (Quota, error)
	Upsert(ctx context.Context, tc tenancy.TenantContext, q Quota) error
	MeasureUsage(ctx context.Context, tc tenancy.TenantContext, missionRunID string, dayStartUTC time.Time) (QuotaUsageSnapshot, error)
}

type IntegrityCheckRepository interface {
	ListRunIDsBatch(ctx context.Context, tc tenancy.TenantContext, afterID string, limit int) ([]string, error)
	// SaveCheckRun upserts by id so the Worker can persist per-batch progress.
	SaveCheckRun(ctx context.Context, tc tenancy.TenantContext, run IntegrityCheckRun) error
	// FindCheckRun returns one sweep scoped to the tenant (polling endpoint).
	FindCheckRun(ctx context.Context, tc tenancy.TenantContext, id string) (IntegrityCheckRun, error)
	ListCheckRuns(ctx context.Context, tc tenancy.TenantContext, limit int) ([]IntegrityCheckRun, error)
}
