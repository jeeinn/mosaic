package queueadapter

import (
	"context"
	"errors"

	"go.laravel.com/workflow"

	"mosaic/application/orchestrator"
	"mosaic/application/ports"
	dommsn "mosaic/domain/mission"
	"mosaic/domain/tenancy"
)

type TeamOrchestratorRunner interface {
	AdvanceRun(ctx context.Context, tc tenancy.TenantContext, runID string) error
	PlanAndFreeze(ctx context.Context, tc tenancy.TenantContext, runID string) (orchestrator.PlanFreezeResult, error)
	ExecuteWorkItemStep(ctx context.Context, tc tenancy.TenantContext, runID, workItemID string) (bool, error)
	MarkRunPaused(ctx context.Context, tc tenancy.TenantContext, runID, workItemID, token string) error
	ContinueRun(ctx context.Context, tc tenancy.TenantContext, runID string) error
	RequestApproval(ctx context.Context, tc tenancy.TenantContext, runID, stageName, wfToken string, isFinalGate bool) (dommsn.Approval, error)
	FinalizeRun(ctx context.Context, tc tenancy.TenantContext, runID string, failedErr string) error
	ListSchedulableWork(ctx context.Context, tc tenancy.TenantContext, runID string) ([]orchestrator.PlannedWorkItem, error)
}

var resolveOrchestrator func(ctx context.Context) TeamOrchestratorRunner

func RegisterOrchestratorResolver(fn func(ctx context.Context) TeamOrchestratorRunner) {
	resolveOrchestrator = fn
}

// MultiAgentMissionWorkflow remains registered so an already-started durable run
// can wake. Progress is read from work items, not from the workflow journal.
type MultiAgentMissionWorkflow struct {
	OrganizationID string `json:"organization_id"`
	WorkspaceID    string `json:"workspace_id"`
	UserID         string `json:"user_id"`
	Role           string `json:"role"`
	RequestID      string `json:"request_id"`
	MissionRunID   string `json:"mission_run_id"`
}

func (w MultiAgentMissionWorkflow) tenantContext() tenancy.TenantContext {
	return tenancy.TenantContext{
		OrganizationID: w.OrganizationID,
		WorkspaceID:    w.WorkspaceID,
		UserID:         w.UserID,
		Role:           tenancy.Role(w.Role),
		RequestID:      w.RequestID,
	}
}

func (w MultiAgentMissionWorkflow) Handle(run *workflow.Run) error {
	tc := w.tenantContext()
	return run.Do("advance-run", func(ctx context.Context) error {
		if resolveOrchestrator == nil {
			return errors.New("workflow: orchestrator resolver not registered")
		}
		orch := resolveOrchestrator(ctx)
		if orch == nil {
			return errors.New("workflow: orchestrator unavailable in context")
		}
		ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), w.RequestID)
		return orch.AdvanceRun(ctx, tc, w.MissionRunID)
	}, workflow.Tries(1))
}

type TeamWorkflowFactory struct{}

var _ ports.TeamWorkflowFactory = TeamWorkflowFactory{}

func (TeamWorkflowFactory) NewTeamMissionWorkflow(tc tenancy.TenantContext, missionRunID string) any {
	return RunSingleAgentJob{
		OrganizationID: tc.OrganizationID,
		WorkspaceID:    tc.WorkspaceID,
		UserID:         tc.UserID,
		Role:           string(tc.Role),
		RequestID:      tc.RequestID,
		MissionRunID:   missionRunID,
	}
}
