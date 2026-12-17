package queueadapter

import (
	"context"
	"errors"
	"strings"
	"time"

	"go.laravel.com/queue"

	"mosaic/application/ports"
	"mosaic/domain/tenancy"
)

type SingleAgentRunner interface {
	ExecuteSingleAgentRun(ctx context.Context, tc tenancy.TenantContext, missionRunID, executionID string) error
}

var resolveRunner func(ctx context.Context) SingleAgentRunner

func RegisterRunnerResolver(fn func(ctx context.Context) SingleAgentRunner) {
	resolveRunner = fn
}

// RunSingleAgentJob runs a solo Agent execution asynchronously on the Queue Worker,
// restoring verified TenantContext from the job payload (ARCHITECTURE.md §6.1 & §9).
type RunSingleAgentJob struct {
	OrganizationID string `json:"organization_id"`
	WorkspaceID    string `json:"workspace_id"`
	UserID         string `json:"user_id"`
	Role           string `json:"role"`
	RequestID      string `json:"request_id"`
	MissionRunID   string `json:"mission_run_id"`
	ExecutionID    string `json:"execution_id"`
}

func (RunSingleAgentJob) JobName() string { return "mosaic.run_single_agent" }

func (RunSingleAgentJob) JobOptions() queue.Options {
	return queue.Options{
		Tries:   2,
		Backoff: []time.Duration{2 * time.Second},
		Timeout: 2 * time.Minute,
	}
}

func (j RunSingleAgentJob) Handle(ctx context.Context) error {
	if resolveRunner == nil {
		return errors.New("queue: single-agent runner resolver not registered")
	}
	runner := resolveRunner(ctx)
	if runner == nil {
		return errors.New("queue: single-agent runner unavailable in context")
	}
	tc := tenancy.TenantContext{
		OrganizationID: j.OrganizationID,
		WorkspaceID:    j.WorkspaceID,
		UserID:         j.UserID,
		Role:           tenancy.Role(j.Role),
		RequestID:      j.RequestID,
	}
	ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), j.RequestID)
	if strings.TrimSpace(j.ExecutionID) != "" {
		return runner.ExecuteSingleAgentRun(ctx, tc, j.MissionRunID, j.ExecutionID)
	}
	if resolveOrchestrator == nil {
		return errors.New("queue: orchestrator resolver not registered")
	}
	orch := resolveOrchestrator(ctx)
	if orch == nil {
		return errors.New("queue: orchestrator unavailable in context")
	}
	return orch.AdvanceRun(ctx, tc, j.MissionRunID)
}

type SingleAgentJobFactory struct{}

var _ ports.SingleAgentJobFactory = SingleAgentJobFactory{}

func (SingleAgentJobFactory) NewSingleAgentJob(tc tenancy.TenantContext, missionRunID, executionID string) any {
	return RunSingleAgentJob{
		OrganizationID: tc.OrganizationID,
		WorkspaceID:    tc.WorkspaceID,
		UserID:         tc.UserID,
		Role:           string(tc.Role),
		RequestID:      tc.RequestID,
		MissionRunID:   missionRunID,
		ExecutionID:    executionID,
	}
}
