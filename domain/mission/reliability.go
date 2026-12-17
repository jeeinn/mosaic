package mission

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

// Approval represents a Human Gate decision bound to a MissionRun snapshot (DOMAIN-MODEL.md §5.6, AC-06).
type Approval struct {
	ID              string         `json:"id"`
	OrganizationID  string         `json:"organization_id"`
	MissionRunID    string         `json:"mission_run_id"`
	WorkItemID      string         `json:"work_item_id,omitempty"`
	StageName       string         `json:"stage_name"`
	WorkflowToken   string         `json:"-"`
	IsFinalGate     bool           `json:"is_final_gate"`
	Status          ApprovalStatus `json:"status"`
	RequestedReason string         `json:"requested_reason"`
	DecidedByUserID string         `json:"decided_by_user_id,omitempty"`
	DecisionNote    string         `json:"decision_note,omitempty"`
	SnapshotHash    string         `json:"snapshot_hash"`
	PayloadHash     string         `json:"payload_hash,omitempty"`
	SealedAt        *time.Time     `json:"sealed_at,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

// ExecutionLease prevents duplicate Worker claiming and enables crash recovery (AC-08, Demo C).
type ExecutionLease struct {
	WorkItemID     string    `json:"work_item_id"`
	OrganizationID string    `json:"organization_id"`
	MissionRunID   string    `json:"mission_run_id"`
	ExecutionID    string    `json:"execution_id"`
	LeaseOwner     string    `json:"lease_owner"`
	LeaseExpiresAt time.Time `json:"lease_expires_at"`
	HeartbeatAt    time.Time `json:"heartbeat_at"`
	AttemptNumber  int       `json:"attempt_number"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// SideEffectRecord deduplicates irreversible/external tool side effects across retries (AC-09).
type SideEffectRecord struct {
	OrganizationID string    `json:"organization_id"`
	IdempotencyKey string    `json:"idempotency_key"`
	MissionRunID   string    `json:"mission_run_id"`
	ExecutionID    string    `json:"execution_id"`
	ToolName       string    `json:"tool_name"`
	Status         string    `json:"status"` // confirmed | failed
	OutputText     string    `json:"output_text"`
	CreatedAt      time.Time `json:"created_at"`
}

type ApprovalRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, apr Approval) error
	FindByID(ctx context.Context, tc tenancy.TenantContext, approvalID string) (Approval, error)
	ListByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]Approval, error)
	ListPending(ctx context.Context, tc tenancy.TenantContext) ([]Approval, error)
	SealDecision(ctx context.Context, tc tenancy.TenantContext, apr Approval) error
}

type LeaseRepository interface {
	AcquireOrReclaim(ctx context.Context, tc tenancy.TenantContext, lease ExecutionLease, now time.Time) (acquired bool, attempt int, err error)
	Release(ctx context.Context, tc tenancy.TenantContext, workItemID, owner string) error
	ListExpired(ctx context.Context, tc tenancy.TenantContext, now time.Time) ([]ExecutionLease, error)
}

type SideEffectRepository interface {
	Find(ctx context.Context, orgID, idempotencyKey string) (SideEffectRecord, bool, error)
	Record(ctx context.Context, rec SideEffectRecord) error
}
