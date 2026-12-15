package ports

import (
	"context"
	"time"

	"mosaic/domain/agent"
	domrt "mosaic/domain/runtime"
	"mosaic/domain/tenancy"
)

// TxManager abstracts database transaction boundaries so application services never import ORM types
// (Port 1 of 4: ORM / Repository — ARCHITECTURE.md §3.1).
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// JobDispatcher abstracts asynchronous queue dispatch
// (Port 3 of 4: Queue & Durable Workflow — ARCHITECTURE.md §3.1).
type JobDispatcher interface {
	Dispatch(ctx context.Context, job any) (string, error)
}

// WorkflowEnginePort decouples Mosaic business Workflow from Laravel Go Durable Workflow.
type WorkflowEnginePort interface {
	Start(ctx context.Context, workflow any) (string, error)
	Cancel(ctx context.Context, runID string, reason string) (bool, error)
	ResumeApproval(ctx context.Context, token string, decision string) (bool, error)
}

// Clock provides UTC timestamps for deterministic testing and cross-DB compatibility.
type Clock interface {
	NowUTC() time.Time
}

// PasswordHasher abstracts password hashing (bcrypt) without leaking framework packages into application/.
type PasswordHasher interface {
	Make(ctx context.Context, plain string) (string, error)
	Check(plain, hashed string) bool
}

// ModelProviderBuilder constructs a runtime ModelProvider from config and decrypted key.
type ModelProviderBuilder interface {
	Build(cfg *agent.ModelProviderConfig, apiKey string) (domrt.ModelProvider, error)
}

// ToolSetBuilder constructs the built-in tool set bound to the active run context.
type ToolSetBuilder interface {
	BuildForRun(workspaceID, projectID, missionRunID, executionID, missionTitle string) []domrt.Tool
}

// SingleAgentJobFactory constructs a concrete queue job payload for async execution
// without coupling application/mission to the jobs/ package.
type SingleAgentJobFactory interface {
	NewSingleAgentJob(tc tenancy.TenantContext, missionRunID, executionID string) any
}

// TeamWorkflowFactory constructs a concrete durable workflow payload for multi-agent orchestration.
type TeamWorkflowFactory interface {
	NewTeamMissionWorkflow(tc tenancy.TenantContext, missionRunID string) any
}

// CloneGCJobFactory constructs the queue payload for a clone directory reclamation sweep
// (ARCHITECTURE.md §7.3, V1.5-S4).
type CloneGCJobFactory interface {
	NewCloneGCJob(tc tenancy.TenantContext, retentionHours, keepPerProject int, dryRun bool) any
}

// IntegrityInspectionJobFactory constructs the queue payload for a background integrity sweep
// without coupling application/governance to the queue adapter (ARCHITECTURE.md §7.2, V1.5-S3).
type IntegrityInspectionJobFactory interface {
	NewIntegrityInspectionJob(tc tenancy.TenantContext, checkID string) any
}
