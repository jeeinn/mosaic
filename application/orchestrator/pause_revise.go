package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

const maxRedosPerRun = 3

func shouldPauseAfter(wi dommsn.WorkItem, items []dommsn.WorkItem) bool {
	if strings.TrimSpace(wi.TeamVersionID) != "" {
		return false
	}
	if wi.StageName == synthesisStageName && wi.ParentNodeKey != "" {
		for _, item := range items {
			if item.NodeKey == wi.ParentNodeKey && item.ParentNodeKey == "" {
				return item.PauseAfter
			}
		}
		return false
	}
	if wi.Step == stepExecute && wi.ParentNodeKey != "" {
		// Multi-step team executions only honour pause_after once the final execute step finishes.
		for _, item := range items {
			if superseded(item.ID, items) || item.Step != stepExecute || item.ParentNodeKey != wi.ParentNodeKey || item.ID == wi.ID {
				continue
			}
			if item.Status != dommsn.WorkItemSucceeded {
				return false
			}
		}
		for _, item := range items {
			if item.NodeKey == wi.ParentNodeKey && !superseded(item.ID, items) {
				return item.PauseAfter
			}
		}
		return false
	}
	if wi.ParentNodeKey != "" {
		return false
	}
	return wi.PauseAfter
}

func unlockReadyWorkItems(s *Service, ctx context.Context, tc tenancy.TenantContext, items []dommsn.WorkItem, now time.Time) error {
	succeeded := map[string]bool{}
	for _, item := range items {
		if item.Status == dommsn.WorkItemSucceeded && !superseded(item.ID, items) {
			succeeded[item.NodeKey] = true
		}
	}
	for _, item := range items {
		if item.Status != dommsn.WorkItemPending || superseded(item.ID, items) {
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
		if ready {
			if err := s.missions.TransitionWorkItemStatus(ctx, tc, item.ID, dommsn.WorkItemPending, dommsn.WorkItemReady, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func superseded(id string, items []dommsn.WorkItem) bool {
	for _, item := range items {
		if item.SupersedesWorkItemID == id {
			return true
		}
	}
	return false
}

func (s *Service) RememberDurableWorkflow(ctx context.Context, tc tenancy.TenantContext, runID, workflowID string) error {
	if strings.TrimSpace(workflowID) == "" {
		return nil
	}
	ctrl, _, err := s.missions.FindRunControl(ctx, tc, runID)
	if err != nil {
		return err
	}
	ctrl.MissionRunID = runID
	ctrl.OrganizationID = tc.OrganizationID
	ctrl.DurableWorkflowID = workflowID
	ctrl.UpdatedAt = s.clock.NowUTC()
	return s.missions.UpsertRunControl(ctx, tc, ctrl)
}

func (s *Service) MarkRunPaused(ctx context.Context, tc tenancy.TenantContext, runID, workItemID, token string) error {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return err
	}
	now := s.clock.NowUTC()
	ctrl, _, err := s.missions.FindRunControl(ctx, tc, runID)
	if err != nil {
		return err
	}
	ctrl.MissionRunID = runID
	ctrl.OrganizationID = tc.OrganizationID
	ctrl.PauseWorkItemID = workItemID
	ctrl.PauseToken = token
	ctrl.UpdatedAt = now
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if run.Status == dommsn.RunRunning {
			if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunRunning, dommsn.RunPaused, "", now); err != nil {
				return err
			}
		}
		if msn.Status == dommsn.MissionRunning {
			if err := s.missions.TransitionMissionStatus(txCtx, tc, msn.ID, dommsn.MissionRunning, dommsn.MissionPaused, now); err != nil {
				return err
			}
		}
		return s.missions.UpsertRunControl(txCtx, tc, ctrl)
	})
}

func (s *Service) ContinueRun(ctx context.Context, tc tenancy.TenantContext, runID string) error {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return err
	}
	now := s.clock.NowUTC()
	items, err := s.missions.ListWorkItemsByRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	ctrl, _, err := s.missions.FindRunControl(ctx, tc, runID)
	if err != nil {
		return err
	}
	ctrl.MissionRunID = runID
	ctrl.OrganizationID = tc.OrganizationID
	ctrl.PauseWorkItemID = ""
	ctrl.PauseToken = ""
	ctrl.UpdatedAt = now
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if run.Status == dommsn.RunPaused {
			if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunPaused, dommsn.RunRunning, "", now); err != nil {
				return err
			}
		}
		if msn.Status == dommsn.MissionPaused {
			if err := s.missions.TransitionMissionStatus(txCtx, tc, msn.ID, dommsn.MissionPaused, dommsn.MissionRunning, now); err != nil {
				return err
			}
		}
		if err := s.missions.UpsertRunControl(txCtx, tc, ctrl); err != nil {
			return err
		}
		return unlockReadyWorkItems(s, txCtx, tc, items, now)
	})
}

func (s *Service) ResumePausedRun(ctx context.Context, tc tenancy.TenantContext, runID, decision string) error {
	if decision == "cancelled" {
		_, err := s.CancelMissionRun(ctx, tc, runID)
		return err
	}
	if err := s.ContinueRun(ctx, tc, runID); err != nil {
		return err
	}
	_, err := s.requeueRun(ctx, tc, runID)
	return err
}

// RevisePausedRun updates this run's goal and/or appends background, then opens
// one new round of the paused stage. The outer stage list is unchanged.
func (s *Service) RevisePausedRun(ctx context.Context, tc tenancy.TenantContext, runID, goal, background string) error {
	if !tc.Role.CanWriteResources() {
		return shared.ErrForbidden
	}
	goal = strings.TrimSpace(goal)
	background = strings.TrimSpace(background)
	if goal == "" && background == "" {
		return fmt.Errorf("%w: a revised goal or extra background is required", shared.ErrInvalidArgument)
	}
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	if run.Status != dommsn.RunPaused {
		return fmt.Errorf("%w: run is not paused", shared.ErrStateConflict)
	}
	items, err := s.missions.ListWorkItemsByRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	ctrl, ok, err := s.missions.FindRunControl(ctx, tc, runID)
	if err != nil {
		return err
	}
	if !ok || strings.TrimSpace(ctrl.PauseWorkItemID) == "" {
		return fmt.Errorf("%w: paused stage is unknown", shared.ErrStateConflict)
	}
	target, found := findCurrentItem(items, ctrl.PauseWorkItemID)
	if !found {
		return shared.ErrNotFound
	}
	if target.ParentNodeKey != "" {
		if parent, ok := findByNodeKey(items, target.ParentNodeKey); ok {
			target = parent
		}
	}
	nextGoal := run.Goal
	if goal != "" {
		nextGoal = goal
	}
	if nextGoal == "" {
		msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
		if err != nil {
			return err
		}
		nextGoal = msn.Goal
	}
	nextBackground := strings.TrimSpace(run.Background)
	if background != "" {
		if nextBackground != "" {
			nextBackground += "\n"
		}
		nextBackground += background
	}
	now := s.clock.NowUTC()
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.UpdateRunText(txCtx, tc, run.ID, nextGoal, nextBackground, now); err != nil {
			return err
		}
		return s.insertNextRound(txCtx, tc, run, target, items, "revise", nextGoal+"\n"+nextBackground, now)
	})
}

func findByNodeKey(items []dommsn.WorkItem, key string) (dommsn.WorkItem, bool) {
	for _, item := range items {
		if item.NodeKey == key && !superseded(item.ID, items) {
			return item, true
		}
	}
	return dommsn.WorkItem{}, false
}

func canFollowUp(wi dommsn.WorkItem) bool {
	return wi.ParentNodeKey == "" && wi.TeamVersionID == "" && wi.StageName != synthesisStageName
}

func redoRoot(target dommsn.WorkItem, items []dommsn.WorkItem) dommsn.WorkItem {
	if target.ParentNodeKey != "" {
		for _, item := range items {
			if item.NodeKey == target.ParentNodeKey && !superseded(item.ID, items) {
				return item
			}
		}
	}
	return target
}

func findCurrentItem(items []dommsn.WorkItem, id string) (dommsn.WorkItem, bool) {
	for _, item := range items {
		if item.ID == id && !superseded(item.ID, items) {
			return item, true
		}
	}
	return dommsn.WorkItem{}, false
}

func (s *Service) insertNextRound(ctx context.Context, tc tenancy.TenantContext, run dommsn.MissionRun, target dommsn.WorkItem, items []dommsn.WorkItem, kind, note string, now time.Time) error {
	nextRound := target.Round + 1
	if nextRound < 2 {
		nextRound = 2
	}
	fresh := target
	fresh.ID = shared.NewID(shared.PrefixWorkItem)
	fresh.NodeKey = target.NodeKey
	fresh.Round = nextRound
	fresh.SupersedesWorkItemID = target.ID
	fresh.Description = note
	fresh.Status = dommsn.WorkItemReady
	fresh.Version = 1
	fresh.CreatedAt = now
	fresh.UpdatedAt = now
	if err := s.missions.CreateWorkItems(ctx, tc, []dommsn.WorkItem{fresh}); err != nil {
		return err
	}
	if err := s.retargetPending(ctx, tc, items, target.NodeKey, fresh.NodeKey, now); err != nil {
		return err
	}
	return s.recordRevision(ctx, tc, run.ID, nextRound, kind, target.ID, note, fresh.ID, now)
}

func (s *Service) insertRedoRound(ctx context.Context, tc tenancy.TenantContext, run dommsn.MissionRun, root dommsn.WorkItem, items []dommsn.WorkItem, note string, now time.Time) error {
	group := []dommsn.WorkItem{root}
	if root.TeamVersionID != "" {
		for _, item := range items {
			if item.ParentNodeKey == root.NodeKey && !superseded(item.ID, items) {
				group = append(group, item)
			}
		}
	} else {
		seen := map[string]bool{root.NodeKey: true}
		changed := true
		for changed {
			changed = false
			for _, item := range items {
				if superseded(item.ID, items) || seen[item.NodeKey] {
					continue
				}
				var deps []string
				_ = json.Unmarshal([]byte(item.DependsOnJSON), &deps)
				for _, dep := range deps {
					if seen[dep] {
						group = append(group, item)
						seen[item.NodeKey] = true
						changed = true
						break
					}
				}
			}
		}
	}
	nextRound := root.Round + 1
	if nextRound < 2 {
		nextRound = 2
	}
	keyMap := map[string]string{}
	var created []dommsn.WorkItem
	for _, old := range group {
		if old.ID != root.ID && old.ParentNodeKey == root.NodeKey {
			if old.Status == dommsn.WorkItemPending || old.Status == dommsn.WorkItemReady {
				_ = s.missions.TransitionWorkItemStatus(ctx, tc, old.ID, old.Status, dommsn.WorkItemCancelled, now)
			}
			continue
		}
		keyMap[old.NodeKey] = fmt.Sprintf("%s#r%d", old.NodeKey, nextRound)
	}
	for _, old := range group {
		newKey, ok := keyMap[old.NodeKey]
		if !ok {
			continue
		}
		var deps []string
		_ = json.Unmarshal([]byte(old.DependsOnJSON), &deps)
		for i, dep := range deps {
			if mapped, ok := keyMap[dep]; ok {
				deps[i] = mapped
			}
		}
		_, depJSON, _ := shared.PayloadHash(deps)
		fresh := old
		fresh.ID = shared.NewID(shared.PrefixWorkItem)
		fresh.NodeKey = newKey
		fresh.Round = nextRound
		fresh.SupersedesWorkItemID = old.ID
		fresh.DependsOnJSON = string(depJSON)
		fresh.Version = 1
		fresh.CreatedAt = now
		fresh.UpdatedAt = now
		if old.ID == root.ID {
			fresh.Description = strings.TrimSpace(old.Description + "\n\nRevision: " + note)
			fresh.Status = dommsn.WorkItemReady
		} else if len(deps) == 0 {
			fresh.Status = dommsn.WorkItemReady
		} else {
			fresh.Status = dommsn.WorkItemPending
		}
		created = append(created, fresh)
		if old.Status == dommsn.WorkItemPending || old.Status == dommsn.WorkItemReady {
			_ = s.missions.TransitionWorkItemStatus(ctx, tc, old.ID, old.Status, dommsn.WorkItemCancelled, now)
		}
	}
	if len(created) == 0 {
		return fmt.Errorf("%w: nothing to redo", shared.ErrInvalidArgument)
	}
	if err := s.missions.CreateWorkItems(ctx, tc, created); err != nil {
		return err
	}
	if root.TeamVersionID != "" {
		if err := s.retargetPending(ctx, tc, items, root.NodeKey+"/synthesis", created[0].NodeKey, now); err != nil {
			return err
		}
	}
	for oldKey, newKey := range keyMap {
		if err := s.retargetPending(ctx, tc, items, oldKey, newKey, now); err != nil {
			return err
		}
	}
	return s.recordRevision(ctx, tc, run.ID, nextRound, "redo", root.ID, note, created[0].ID, now)
}

func (s *Service) retargetPending(ctx context.Context, tc tenancy.TenantContext, items []dommsn.WorkItem, from, to string, now time.Time) error {
	for _, item := range items {
		if item.Status != dommsn.WorkItemPending || superseded(item.ID, items) {
			continue
		}
		var deps []string
		_ = json.Unmarshal([]byte(item.DependsOnJSON), &deps)
		next, changed := replaceDepKey(deps, from, to)
		if !changed {
			continue
		}
		_, raw, err := shared.PayloadHash(next)
		if err != nil {
			return err
		}
		if err := s.missions.UpdateWorkItemDepends(ctx, tc, item.ID, string(raw), now); err != nil && err != shared.ErrStateConflict {
			return err
		}
	}
	return nil
}

func (s *Service) recordRevision(ctx context.Context, tc tenancy.TenantContext, runID string, round int, kind, targetID, note, recordID string, now time.Time) error {
	rev := dommsn.RunRevision{
		ID:               shared.NewID(shared.PrefixRunRevision),
		OrganizationID:   tc.OrganizationID,
		MissionRunID:     runID,
		Round:            round,
		Kind:             kind,
		TargetWorkItemID: targetID,
		Note:             note,
		CreatedAt:        now,
	}
	if err := s.missions.InsertRunRevision(ctx, tc, rev); err != nil {
		return err
	}
	hash, canonical, err := shared.PayloadHash(map[string]any{
		"run_id": runID, "round": round, "kind": kind, "target_work_item_id": targetID, "note": note,
	})
	if err != nil {
		return err
	}
	return s.appendEvidence(ctx, tc, runID, domgov.EvidenceRunRevision, recordID, canonical, hash, now)
}
