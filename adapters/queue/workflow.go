package queueadapter

import (
	"context"
	"errors"

	"go.laravel.com/workflow"

	"mosaic/application/orchestrator"
	"mosaic/application/ports"
	dommsn "mosaic/domain/mission"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

type TeamOrchestratorRunner interface {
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

// MultiAgentMissionWorkflow adapts Laravel Go Durable Workflow to Mosaic's Orchestrator
// while keeping business workflow rules strictly inside domain/ and application/ (ARCHITECTURE.md §5.2).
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

	planRes, err := run.Step("plan-and-freeze", func(ctx context.Context) (orchestrator.PlanFreezeResult, error) {
		if resolveOrchestrator == nil {
			return orchestrator.PlanFreezeResult{}, workflow.Fatal(errors.New("workflow: orchestrator resolver not registered"))
		}
		orch := resolveOrchestrator(ctx)
		if orch == nil {
			return orchestrator.PlanFreezeResult{}, workflow.Fatal(errors.New("workflow: orchestrator unavailable in context"))
		}
		ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), w.RequestID)
		res, err := orch.PlanAndFreeze(ctx, tc, w.MissionRunID)
		if err != nil {
			return orchestrator.PlanFreezeResult{}, workflow.Fatal(err)
		}
		return res, nil
	}, workflow.Tries(1))
	if err != nil {
		return err
	}

	// One worker, readiness order (ARCHITECTURE.md §4.3b). A failed branch blocks
	// only its dependents; siblings that are already ready still run.
	stepFailure := ""
	succeeded := map[string]bool{}
	failed := map[string]bool{}
	left := make([]orchestrator.PlannedWorkItem, len(planRes.Items))
	copy(left, planRes.Items)
	for len(left) > 0 {
		nodes := make([]domwf.WorkNode, len(left))
		byKey := make(map[string]orchestrator.PlannedWorkItem, len(left))
		for i, item := range left {
			nodes[i] = domwf.WorkNode{Key: item.NodeKey, DependsOn: item.DependsOn}
			byKey[item.NodeKey] = item
		}
		ready, waiting, blocked := domwf.PartitionReady(nodes, succeeded, failed)
		for _, node := range blocked {
			failed[node.Key] = true
			if stepFailure == "" {
				stepFailure = "upstream dependency failed for " + node.Key
			}
		}
		if len(ready) == 0 {
			if len(waiting) > 0 && stepFailure == "" {
				stepFailure = "dag has no ready work item"
			}
			break
		}
		progressed := false
		for _, node := range ready {
			wi := byKey[node.Key]
			paused, err := run.Step("work-outcome-"+wi.WorkItemID, func(ctx context.Context) (bool, error) {
				orch := resolveOrchestrator(ctx)
				ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), w.RequestID)
				return orch.ExecuteWorkItemStep(ctx, tc, w.MissionRunID, wi.WorkItemID)
			}, workflow.Tries(1))
			if err != nil {
				failed[wi.NodeKey] = true
				if stepFailure == "" {
					stepFailure = err.Error()
				}
				continue
			}
			succeeded[wi.NodeKey] = true
			if paused {
				token := workflow.Token[string]("pause:" + w.MissionRunID + ":" + wi.WorkItemID)
				if err := run.Do("mark-paused-"+wi.WorkItemID, func(ctx context.Context) error {
					orch := resolveOrchestrator(ctx)
					ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), w.RequestID)
					return orch.MarkRunPaused(ctx, tc, w.MissionRunID, wi.WorkItemID, string(token))
				}, workflow.Tries(1)); err != nil {
					return err
				}
				decision, waitErr := run.WaitFor(token)
				if waitErr != nil {
					return waitErr
				}
				if decision == "cancelled" {
					return nil
				}
				if err := run.Do("continue-"+wi.WorkItemID, func(ctx context.Context) error {
					orch := resolveOrchestrator(ctx)
					ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), w.RequestID)
					return orch.ContinueRun(ctx, tc, w.MissionRunID)
				}, workflow.Tries(1)); err != nil {
					return err
				}
			}
			open, listErr := run.Step("schedule-after-"+wi.WorkItemID, func(ctx context.Context) ([]orchestrator.PlannedWorkItem, error) {
				orch := resolveOrchestrator(ctx)
				ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), w.RequestID)
				return orch.ListSchedulableWork(ctx, tc, w.MissionRunID)
			}, workflow.Tries(1))
			if listErr != nil {
				return listErr
			}
			left = left[:0]
			for _, item := range open {
				if succeeded[item.NodeKey] || failed[item.NodeKey] {
					continue
				}
				left = append(left, item)
			}
			progressed = true
			break
		}
		if progressed {
			continue
		}
		left = left[:0]
		for _, node := range waiting {
			if failed[node.Key] {
				continue
			}
			left = append(left, byKey[node.Key])
		}
	}

	// Human Gate final approval: durably suspend via WaitFor(token) until human decides (AC-06)!
	if stepFailure == "" && planRes.RequiresFinalApproval {
		token := run.NewToken[string]()
		if err := run.Do("request-final-approval", func(ctx context.Context) error {
			orch := resolveOrchestrator(ctx)
			ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), w.RequestID)
			_, err := orch.RequestApproval(ctx, tc, w.MissionRunID, planRes.ApprovalStageName, string(token), true)
			return err
		}, workflow.Tries(1)); err != nil {
			return err
		}

		// Suspends durably; DecideApproval transitions Mission/Run directly to completed/failed
		// and resumes this token so the workflow closes cleanly.
		_, err := run.WaitFor(token)
		return err
	}

	return run.Do("finalize-run", func(ctx context.Context) error {
		orch := resolveOrchestrator(ctx)
		ctx = tenancy.WithRequestID(tenancy.WithTenant(ctx, tc), w.RequestID)
		return orch.FinalizeRun(ctx, tc, w.MissionRunID, stepFailure)
	}, workflow.Tries(1))
}

type TeamWorkflowFactory struct{}

var _ ports.TeamWorkflowFactory = TeamWorkflowFactory{}

func (TeamWorkflowFactory) NewTeamMissionWorkflow(tc tenancy.TenantContext, missionRunID string) any {
	return MultiAgentMissionWorkflow{
		OrganizationID: tc.OrganizationID,
		WorkspaceID:    tc.WorkspaceID,
		UserID:         tc.UserID,
		Role:           string(tc.Role),
		RequestID:      tc.RequestID,
		MissionRunID:   missionRunID,
	}
}
