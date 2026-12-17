package governance

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

// RunSnapshot freezes the four-version configuration baseline for a MissionRun (DOMAIN-MODEL.md §6.1).
type RunSnapshot struct {
	ID                  string    `json:"id"`
	OrganizationID      string    `json:"organization_id"`
	MissionRunID        string    `json:"mission_run_id"`
	WorkflowVersionID   string    `json:"workflow_version_id,omitempty"`
	TeamVersionID       string    `json:"team_version_id,omitempty"`
	AgentVersionIDsJSON string    `json:"agent_version_ids_json"`
	PlanSnapshotJSON    string    `json:"plan_snapshot_json"`
	ConfigSnapshotHash  string    `json:"config_snapshot_hash"`
	CreatedAt           time.Time `json:"created_at"`
}

type EvidenceRecordType string

const (
	EvidenceConfigSnapshot  EvidenceRecordType = "config_snapshot"
	EvidenceTeamPlan        EvidenceRecordType = "team_plan"
	EvidenceRunRevision     EvidenceRecordType = "run_revision"
	EvidenceExecutionSealed EvidenceRecordType = "execution_sealed"
	EvidenceApprovalDecided EvidenceRecordType = "approval_decided"
	EvidenceArtifactCreated EvidenceRecordType = "artifact_created"
)

// EvidenceEntry is an Append-Only per-MissionRun SHA-256 hash-chain node (DOMAIN-MODEL.md §6.2).
type EvidenceEntry struct {
	ID             string             `json:"id"`
	OrganizationID string             `json:"organization_id"`
	MissionRunID   string             `json:"mission_run_id"`
	Seq            int                `json:"seq"`
	RecordType     EvidenceRecordType `json:"record_type"`
	RecordID       string             `json:"record_id"`
	PayloadJSON    string             `json:"payload_json"`
	PayloadHash    string             `json:"payload_hash"`
	PrevChainHash  string             `json:"prev_chain_hash"`
	ChainHash      string             `json:"chain_hash"`
	CreatedAt      time.Time          `json:"created_at"`
}

// RunIntegrityReport summarizes real-time verification of a MissionRun's hash chain and artifact files.
type RunIntegrityReport struct {
	MissionRunID       string   `json:"mission_run_id"`
	Verified           bool     `json:"verified"`
	ConfigSnapshotHash string   `json:"config_snapshot_hash"`
	HeadChainHash      string   `json:"head_chain_hash"`
	CheckedEntries     int      `json:"checked_entries"`
	CheckedArtifacts   int      `json:"checked_artifacts"`
	Issues             []string `json:"issues"`
}

// RunSpec is the immutable submission-time execution specification (Append-Only).
// It freezes everything execution needs so workers never resolve mutable
// current_version_id pointers after submission.
type RunSpec struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	MissionRunID   string    `json:"mission_run_id"`
	SpecJSON       string    `json:"spec_json"`
	SpecHash       string    `json:"spec_hash"`
	CreatedAt      time.Time `json:"created_at"`
}

type EvidenceRepository interface {
	CreateRunSpec(ctx context.Context, tc tenancy.TenantContext, spec RunSpec) error
	FindRunSpec(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (RunSpec, error)
	CreateRunSnapshot(ctx context.Context, tc tenancy.TenantContext, snap RunSnapshot) error
	FindRunSnapshot(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (RunSnapshot, error)
	AppendEvidence(ctx context.Context, tc tenancy.TenantContext, entry EvidenceEntry) error
	ListEvidenceByRun(ctx context.Context, tc tenancy.TenantContext, missionRunID string) ([]EvidenceEntry, error)
	LatestEvidence(ctx context.Context, tc tenancy.TenantContext, missionRunID string) (EvidenceEntry, bool, error)
}
