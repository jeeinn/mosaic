package queueadapter

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/queue"

	"mosaic/application/ports"
	"mosaic/domain/tenancy"
)

// CloneGCRunner is implemented by the orchestrator wrapper; primitives only, so the queue layer
// never imports application types (ARCHITECTURE.md §7.3).
type CloneGCRunner interface {
	ExecuteCloneGC(ctx context.Context, tc tenancy.TenantContext, retentionHours, keepPerProject int, dryRun bool) error
}

var resolveCloneGC func(ctx context.Context) CloneGCRunner

// RegisterCloneGCResolver wires the runner used by CloneGCJob.Handle.
func RegisterCloneGCResolver(fn func(ctx context.Context) CloneGCRunner) {
	resolveCloneGC = fn
}

// CloneGCJob reclaims expired run clone directories for one tenant (ARCHITECTURE.md §7.3).
// Tries=1: deletion is not blindly retried; a failure is audited and the next run reconciles.
type CloneGCJob struct {
	OrganizationID string `json:"organization_id"`
	WorkspaceID    string `json:"workspace_id"`
	UserID         string `json:"user_id"`
	Role           string `json:"role"`
	RequestID      string `json:"request_id"`
	RetentionHours int    `json:"retention_hours"`
	KeepPerProject int    `json:"keep_per_project"`
	DryRun         bool   `json:"dry_run"`
}

func (CloneGCJob) JobName() string { return "mosaic.clone_gc" }

func (CloneGCJob) JobOptions() queue.Options {
	return queue.Options{
		Tries:   1,
		Timeout: 10 * time.Minute,
	}
}

func (j CloneGCJob) Handle(ctx context.Context) error {
	if resolveCloneGC == nil {
		return errors.New("queue: clone gc resolver not registered")
	}
	runner := resolveCloneGC(ctx)
	if runner == nil {
		return errors.New("queue: clone gc runner unavailable in context")
	}
	tc := tenancy.TenantContext{
		OrganizationID: j.OrganizationID,
		WorkspaceID:    j.WorkspaceID,
		UserID:         j.UserID,
		Role:           tenancy.Role(j.Role),
		RequestID:      j.RequestID,
	}
	ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), j.RequestID)
	return runner.ExecuteCloneGC(ctx, tc, j.RetentionHours, j.KeepPerProject, j.DryRun)
}

// CloneGCJobFactory builds the payload from application/ without importing this package.
type CloneGCJobFactory struct{}

var _ ports.CloneGCJobFactory = CloneGCJobFactory{}

func (CloneGCJobFactory) NewCloneGCJob(tc tenancy.TenantContext, retentionHours, keepPerProject int, dryRun bool) any {
	return CloneGCJob{
		OrganizationID: tc.OrganizationID,
		WorkspaceID:    tc.WorkspaceID,
		UserID:         tc.UserID,
		Role:           string(tc.Role),
		RequestID:      tc.RequestID,
		RetentionHours: retentionHours,
		KeepPerProject: keepPerProject,
		DryRun:         dryRun,
	}
}
