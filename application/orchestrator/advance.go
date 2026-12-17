package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	dommsn "mosaic/domain/mission"
	"mosaic/domain/shared"
	domtm "mosaic/domain/team"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

const (
	stepAgent    = "agent"
	stepApproval = "approval"
	stepTeam     = "team"
	stepDispatch = "dispatch"
	stepAdvice   = "advice"
	stepRuling   = "ruling"
	stepExecute  = "execute"
)

// AdvanceRun executes at most one ready work item, then queues itself again
// while the run still has runnable work. The work-item table is the schedule.
func (s *Service) AdvanceRun(ctx context.Context, tc tenancy.TenantContext, runID string) error {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	switch run.Status {
	case dommsn.RunCompleted, dommsn.RunFailed, dommsn.RunCancelled, dommsn.RunPaused, dommsn.RunWaitingApproval:
		return nil
	}
	items, err := s.missions.ListWorkItemsByRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		if _, err := s.PlanAndFreeze(ctx, tc, runID); err != nil {
			return err
		}
		items, err = s.missions.ListWorkItemsByRun(ctx, tc, runID)
		if err != nil {
			return err
		}
	}
	for _, item := range items {
		if superseded(item.ID, items) || item.Step != stepTeam || item.Status != dommsn.WorkItemReady {
			continue
		}
		if err := s.expandTeam(ctx, tc, item); err != nil {
			_ = s.FinalizeRun(ctx, tc, runID, err.Error())
			return nil
		}
		_, err := s.requeueRun(ctx, tc, runID)
		return err
	}
	next, ok := pickReady(items)
	if !ok {
		return s.finishIdleRun(ctx, tc, run, items)
	}
	if next.Step == stepApproval {
		_, err := s.RequestApproval(ctx, tc, runID, next.StageName, "", true)
		return err
	}
	paused, err := s.ExecuteWorkItemStep(ctx, tc, runID, next.ID)
	if err != nil {
		_ = s.FinalizeRun(ctx, tc, runID, err.Error())
		return nil
	}
	if paused {
		return s.MarkRunPaused(ctx, tc, runID, next.ID, "")
	}
	_, err = s.requeueRun(ctx, tc, runID)
	return err
}

func (s *Service) requeueRun(ctx context.Context, tc tenancy.TenantContext, runID string) (string, error) {
	if s.jobs == nil || s.wfFactory == nil {
		return "", fmt.Errorf("%w: run queue is not configured", shared.ErrInvalidArgument)
	}
	return s.jobs.Dispatch(ctx, s.wfFactory.NewTeamMissionWorkflow(tc, runID))
}

func (s *Service) expandTeam(ctx context.Context, tc tenancy.TenantContext, teamItem dommsn.WorkItem) error {
	now := s.clock.NowUTC()
	tm, err := s.teams.FindByID(ctx, tc, teamItem.TeamVersionID)
	if err != nil {
		return err
	}
	leadID := tm.LeadAgentID
	var members []domtm.MemberSpec
	_ = json.Unmarshal([]byte(tm.MembersJSON), &members)
	dispatch := teamItem
	dispatch.ID = shared.NewID(shared.PrefixWorkItem)
	dispatch.NodeKey = teamItem.NodeKey + "/dispatch"
	dispatch.ParentNodeKey = teamItem.NodeKey
	dispatch.Title = "团长派活"
	dispatch.Description = dispatchPrompt(teamItem, leadID, members)
	dispatch.AgentID = leadID
	dispatch.AgentVersionID = leadID
	dispatch.Step = stepDispatch
	dispatch.DependsOnJSON = "[]"
	dispatch.PauseAfter = false
	dispatch.Status = dommsn.WorkItemReady
	dispatch.CreatedAt = now
	dispatch.UpdatedAt = now
	if err := s.missions.CreateWorkItems(ctx, tc, []dommsn.WorkItem{dispatch}); err != nil {
		return err
	}
	return s.missions.TransitionWorkItemStatus(ctx, tc, teamItem.ID, dommsn.WorkItemReady, dommsn.WorkItemRunning, now)
}

func workItemStep(node domwf.PlanNode) string {
	if strings.TrimSpace(node.TeamID) != "" {
		return stepTeam
	}
	return stepAgent
}

func dispatchPrompt(teamItem dommsn.WorkItem, leadID string, members []domtm.MemberSpec) string {
	var b strings.Builder
	b.WriteString("TEAM_LEAD_DISPATCH\nYou are the team lead. Name the members to consult and the question for each.\n")
	b.WriteString("Return JSON only: {\"consults\":[{\"agent_id\":\"...\",\"question\":\"...\"}]} or {\"declined\":true,\"reason\":\"...\"}.\n")
	b.WriteString("Lead: " + leadID + "\nMembers:\n")
	for _, m := range members {
		if strings.TrimSpace(m.AgentID) == "" || m.AgentID == leadID {
			continue
		}
		b.WriteString("- id=" + m.AgentID + " responsibility=" + m.Responsibility + "\n")
	}
	b.WriteString("Stage: " + teamItem.StageName)
	return b.String()
}

func pickReady(items []dommsn.WorkItem) (dommsn.WorkItem, bool) {
	succeeded := map[string]bool{}
	for _, item := range items {
		if item.Status == dommsn.WorkItemSucceeded && !superseded(item.ID, items) {
			succeeded[item.NodeKey] = true
		}
	}
	var found dommsn.WorkItem
	ok := false
	for _, item := range items {
		if superseded(item.ID, items) || item.Status != dommsn.WorkItemReady || item.Step == stepTeam {
			continue
		}
		var deps []string
		_ = json.Unmarshal([]byte(item.DependsOnJSON), &deps)
		ready := true
		for _, dep := range deps {
			if !succeeded[dep] {
				ready = false
				break
			}
		}
		if ready && (!ok || item.Priority > found.Priority) {
			found = item
			ok = true
		}
	}
	return found, ok
}

func (s *Service) finishIdleRun(ctx context.Context, tc tenancy.TenantContext, run dommsn.MissionRun, items []dommsn.WorkItem) error {
	for _, item := range items {
		if superseded(item.ID, items) {
			continue
		}
		switch item.Status {
		case dommsn.WorkItemFailed:
			return s.FinalizeRun(ctx, tc, run.ID, "work item failed: "+item.Title)
		case dommsn.WorkItemPending, dommsn.WorkItemReady, dommsn.WorkItemRunning, dommsn.WorkItemBlocked:
			return nil
		}
	}
	spec, ok, err := s.findRunSpec(ctx, tc, run.ID)
	if err != nil {
		return err
	}
	if ok {
		for _, st := range spec.Stages {
			if domwf.IsApprovalStage(st) {
				_, err := s.RequestApproval(ctx, tc, run.ID, st.Name, "", true)
				return err
			}
		}
	}
	return s.FinalizeRun(ctx, tc, run.ID, "")
}
