package queueadapter

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/queue"

	"mosaic/application/ports"
	"mosaic/domain/tenancy"
)

// IntegrityInspectorRunner is implemented by the governance service wrapper; the job only rebuilds
// the tenant context and calls back, so application/ stays queue-agnostic (V1.5-S3).
type IntegrityInspectorRunner interface {
	ExecuteIntegrityInspection(ctx context.Context, tc tenancy.TenantContext, checkID string) error
}

var resolveIntegrityInspector func(ctx context.Context) IntegrityInspectorRunner

// RegisterIntegrityInspectorResolver wires the runner used by IntegrityInspectionJob.Handle.
func RegisterIntegrityInspectorResolver(fn func(ctx context.Context) IntegrityInspectorRunner) {
	resolveIntegrityInspector = fn
}

// IntegrityInspectionJob runs one rate-limited integrity sweep on the Queue Worker
// (ARCHITECTURE.md §7.2). Retries are safe: progress is checkpointed per batch and terminal rows
// short-circuit, so a re-delivery resumes instead of rescanning.
type IntegrityInspectionJob struct {
	OrganizationID string `json:"organization_id"`
	WorkspaceID    string `json:"workspace_id"`
	UserID         string `json:"user_id"`
	Role           string `json:"role"`
	RequestID      string `json:"request_id"`
	CheckID        string `json:"check_id"`
}

func (IntegrityInspectionJob) JobName() string { return "mosaic.integrity_inspection" }

func (IntegrityInspectionJob) JobOptions() queue.Options {
	return queue.Options{
		Tries:   2,
		Backoff: []time.Duration{5 * time.Second},
		Timeout: 35 * time.Minute, // max_duration hard cap is 30m; leave headroom
	}
}

func (j IntegrityInspectionJob) Handle(ctx context.Context) error {
	if resolveIntegrityInspector == nil {
		return errors.New("queue: integrity inspector resolver not registered")
	}
	runner := resolveIntegrityInspector(ctx)
	if runner == nil {
		return errors.New("queue: integrity inspector unavailable in context")
	}
	tc := tenancy.TenantContext{
		OrganizationID: j.OrganizationID,
		WorkspaceID:    j.WorkspaceID,
		UserID:         j.UserID,
		Role:           tenancy.Role(j.Role),
		RequestID:      j.RequestID,
	}
	ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), j.RequestID)
	return runner.ExecuteIntegrityInspection(ctx, tc, j.CheckID)
}

// IntegrityInspectionJobFactory builds the payload from application/ without importing this package.
type IntegrityInspectionJobFactory struct{}

var _ ports.IntegrityInspectionJobFactory = IntegrityInspectionJobFactory{}

func (IntegrityInspectionJobFactory) NewIntegrityInspectionJob(tc tenancy.TenantContext, checkID string) any {
	return IntegrityInspectionJob{
		OrganizationID: tc.OrganizationID,
		WorkspaceID:    tc.WorkspaceID,
		UserID:         tc.UserID,
		Role:           string(tc.Role),
		RequestID:      tc.RequestID,
		CheckID:        checkID,
	}
}
