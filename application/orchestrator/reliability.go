package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"mosaic/application/ports"
	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	domvcs "mosaic/domain/vcs"
	domwf "mosaic/domain/workflow"
)

type DecideApprovalInput struct {
	Decision string // "approved" | "rejected"
	Note     string
}

type RecoveryReport struct {
	ExpiredLeasesFound int      `json:"expired_leases_found"`
	RecoveredWorkItems []string `json:"recovered_work_items"`
}

func (s *Service) WithReliabilityRepos(approvals dommsn.ApprovalRepository, leases dommsn.LeaseRepository, tenancyRepo tenancy.TenancyRepository) {
	s.approvals = approvals
	s.leases = leases
	s.tenancy = tenancyRepo
}

func (s *Service) WithSideEffects(repo dommsn.SideEffectRepository) {
	s.sideEffects = repo
}

func (s *Service) WithArtifactStorage(store domrt.ArtifactStorage) {
	s.storage = store
}

// WithWebhookSender injects the outbound webhook Port (ARCHITECTURE.md §3.4).
func (s *Service) WithWebhookSender(sender domgov.WebhookSender) {
	s.webhooks = sender
}

// WithRepoProvider injects the VCS Port (ARCHITECTURE.md §3.4).
func (s *Service) WithRepoProvider(repo domvcs.RepoProvider) {
	s.repo = repo
}

// WithCloneReclaimer injects the clone directory Port used by the reclamation Job
// (ARCHITECTURE.md §7.3, V1.5-S4).
func (s *Service) WithCloneReclaimer(reclaimer domvcs.CloneReclaimer) {
	s.reclaimer = reclaimer
}

// WithCloneGCQueue injects the queue Port for clone reclamation.
func (s *Service) WithCloneGCQueue(dispatcher ports.JobDispatcher, factory ports.CloneGCJobFactory) {
	s.jobs = dispatcher
	s.cloneGCJob = factory
}

// RequestApproval creates a pending Human Gate Approval bound to RunSnapshot and pauses
// Mission + MissionRun into waiting_approval via CAS (AC-06).
func (s *Service) RequestApproval(ctx context.Context, tc tenancy.TenantContext, runID, stageName, wfToken string, isFinalGate bool) (dommsn.Approval, error) {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return dommsn.Approval{}, err
	}
	snapshotHash := ""
	if rec, recErr := s.evidence.FindRunSpec(ctx, tc, runID); recErr == nil {
		snapshotHash = rec.SpecHash
	}

	now := s.clock.NowUTC()
	apr := dommsn.Approval{
		ID:              shared.NewID(shared.PrefixApproval),
		OrganizationID:  tc.OrganizationID,
		MissionRunID:    runID,
		StageName:       stageName,
		WorkflowToken:   wfToken,
		IsFinalGate:     isFinalGate,
		Status:          dommsn.ApprovalPending,
		RequestedReason: fmt.Sprintf("工作流在阶段「%s」等待人工审批：确认无误后批准，否则驳回。", stageName),
		SnapshotHash:    snapshotHash,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.approvals.Create(txCtx, tc, apr); err != nil {
			return err
		}
		if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunRunning, dommsn.RunWaitingApproval, "", now); err != nil {
			return err
		}
		return s.missions.TransitionMissionStatus(txCtx, tc, run.MissionID, dommsn.MissionRunning, dommsn.MissionWaitingApproval, now)
	})
	if err != nil {
		return dommsn.Approval{}, err
	}
	s.dispatchWebhooks(ctx, tc, "mission_run.waiting_approval", runID, map[string]any{
		"approval_id": apr.ID,
		"stage_name":  stageName,
	})
	return apr, nil
}

// DecideApproval records an immutable sealed human decision, appends evidence_ledger + AuditLog,
// transitions MissionRun & Mission via CAS (including waiting_approval -> completed for final gates!),
// and resumes the suspended Durable Workflow (AC-06, DOMAIN-MODEL.md §5.2 & §5.6).
func (s *Service) DecideApproval(ctx context.Context, tc tenancy.TenantContext, approvalID string, in DecideApprovalInput) (dommsn.Approval, error) {
	if !tc.Role.CanWriteResources() {
		return dommsn.Approval{}, shared.ErrForbidden
	}
	dec := dommsn.ApprovalStatus(strings.ToLower(strings.TrimSpace(in.Decision)))
	if dec != dommsn.ApprovalApproved && dec != dommsn.ApprovalRejected {
		return dommsn.Approval{}, fmt.Errorf("%w: decision must be 'approved' or 'rejected'", shared.ErrInvalidArgument)
	}

	apr, err := s.approvals.FindByID(ctx, tc, approvalID)
	if err != nil {
		return dommsn.Approval{}, err
	}
	if err := dommsn.ValidateApprovalTransition(apr.Status, dec); err != nil {
		return dommsn.Approval{}, err
	}
	run, err := s.missions.FindRun(ctx, tc, apr.MissionRunID)
	if err != nil {
		return dommsn.Approval{}, err
	}

	now := s.clock.NowUTC()
	note := strings.TrimSpace(in.Note)
	decisionPayload := map[string]any{
		"approval_id":    apr.ID,
		"mission_run_id": apr.MissionRunID,
		"stage_name":     apr.StageName,
		"decision":       string(dec),
		"decided_by":     tc.UserID,
		"decision_note":  note,
		"snapshot_hash":  apr.SnapshotHash,
		"decided_at":     now.Format("2006-01-02T15:04:05.000Z"),
	}
	payloadHash, decisionCanonical, err := shared.PayloadHash(decisionPayload)
	if err != nil {
		return dommsn.Approval{}, err
	}

	apr.Status = dec
	apr.DecidedByUserID = tc.UserID
	apr.DecisionNote = note
	apr.PayloadHash = payloadHash
	apr.SealedAt = &now
	apr.UpdatedAt = now

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.approvals.SealDecision(txCtx, tc, apr); err != nil {
			return err
		}
		if err := s.appendEvidence(txCtx, tc, run.ID, domgov.EvidenceApprovalDecided, apr.ID, decisionCanonical, payloadHash, now); err != nil {
			return err
		}
		if err := s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "approval.decided", "approval", apr.ID, string(dec), tc.RequestID, map[string]any{
			"mission_run_id": apr.MissionRunID,
			"stage_name":     apr.StageName,
			"is_final_gate":  apr.IsFinalGate,
		}); err != nil {
			return err
		}

		// Ensure any artifacts produced before the final gate are recorded in evidence_ledger
		if dec == dommsn.ApprovalApproved && apr.IsFinalGate {
			if err := s.recordMissingArtifactsInLedger(txCtx, tc, run.ID, now); err != nil {
				return err
			}
			// Explicitly exercises waiting_approval -> completed (DOMAIN-MODEL.md §5.2 & §5.3)!
			if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunWaitingApproval, dommsn.RunCompleted, "", now); err != nil {
				return err
			}
			return s.missions.TransitionMissionStatus(txCtx, tc, run.MissionID, dommsn.MissionWaitingApproval, dommsn.MissionCompleted, now)
		}
		if dec == dommsn.ApprovalApproved && !apr.IsFinalGate {
			if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunWaitingApproval, dommsn.RunRunning, "", now); err != nil {
				return err
			}
			return s.missions.TransitionMissionStatus(txCtx, tc, run.MissionID, dommsn.MissionWaitingApproval, dommsn.MissionRunning, now)
		}
		// Rejected
		reason := "rejected by human reviewer"
		if note != "" {
			reason = "rejected: " + note
		}
		if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunWaitingApproval, dommsn.RunFailed, reason, now); err != nil {
			return err
		}
		return s.missions.TransitionMissionStatus(txCtx, tc, run.MissionID, dommsn.MissionWaitingApproval, dommsn.MissionFailed, now)
	})
	if err != nil {
		return dommsn.Approval{}, err
	}

	// Wake up suspended Durable Workflow after DB transaction commits
	if apr.WorkflowToken != "" {
		_, _ = s.workflows.ResumeApproval(ctx, apr.WorkflowToken, string(dec))
	}
	switch dec {
	case dommsn.ApprovalApproved:
		if apr.IsFinalGate {
			s.dispatchWebhooks(ctx, tc, "mission_run.completed", apr.MissionRunID, map[string]any{"approval_id": apr.ID})
		}
	case dommsn.ApprovalRejected:
		s.dispatchWebhooks(ctx, tc, "mission_run.failed", apr.MissionRunID, map[string]any{"approval_id": apr.ID, "reason": "rejected"})
	}

	return apr, nil
}

func (s *Service) ListPendingApprovals(ctx context.Context, tc tenancy.TenantContext) ([]dommsn.Approval, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.approvals.ListPending(ctx, tc)
}

// CancelMissionRun cooperatively cancels a running, queued, or waiting_approval MissionRun via CAS.
func (s *Service) CancelMissionRun(ctx context.Context, tc tenancy.TenantContext, runID string) (dommsn.MissionRun, error) {
	if !tc.Role.CanWriteResources() {
		return dommsn.MissionRun{}, shared.ErrForbidden
	}
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return dommsn.MissionRun{}, err
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return dommsn.MissionRun{}, err
	}
	now := s.clock.NowUTC()

	// Cancel any in-flight runtime executions first
	if exes, err := s.missions.ListExecutionsByRun(ctx, tc, runID); err == nil {
		for _, ex := range exes {
			if ex.Status == dommsn.ExecutionRunning {
				_ = s.runtime.Cancel(ctx, ex.ID)
			}
		}
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, run.Status, dommsn.RunCancelled, "cancelled by user", now); err != nil {
			return err
		}
		if dommsn.CanTransitionMission(msn.Status, dommsn.MissionCancelled) {
			if err := s.missions.TransitionMissionStatus(txCtx, tc, msn.ID, msn.Status, dommsn.MissionCancelled, now); err != nil {
				return err
			}
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "mission_run.cancelled", "mission_run", run.ID, "cancelled", tc.RequestID, nil)
	})
	if err != nil {
		return dommsn.MissionRun{}, err
	}
	if ctrl, ok, ctrlErr := s.missions.FindRunControl(ctx, tc, runID); ctrlErr == nil && ok {
		if ctrl.PauseToken != "" && s.workflows != nil {
			_, _ = s.workflows.ResumeApproval(ctx, ctrl.PauseToken, "cancelled")
		}
		if ctrl.DurableWorkflowID != "" && s.workflows != nil {
			_, _ = s.workflows.Cancel(ctx, ctrl.DurableWorkflowID, "cancelled by user")
		}
	}
	s.dispatchWebhooks(ctx, tc, "mission_run.cancelled", runID, nil)
	return s.missions.FindRun(ctx, tc, runID)
}

// RecoverExpiredLeases detects expired ExecutionLeases left behind by crashed Workers,
// transitions stuck running WorkItems back to ready via CAS, and marks stale Executions failed (AC-08, Demo C).
func (s *Service) RecoverExpiredLeases(ctx context.Context, tc tenancy.TenantContext) (RecoveryReport, error) {
	if s.leases == nil {
		return RecoveryReport{}, nil
	}
	now := s.clock.NowUTC()
	expired, err := s.leases.ListExpired(ctx, tc, now)
	if err != nil {
		return RecoveryReport{}, err
	}
	rep := RecoveryReport{
		ExpiredLeasesFound: len(expired),
		RecoveredWorkItems: []string{},
	}
	for _, l := range expired {
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			wi, err := s.missions.FindWorkItem(txCtx, tc, l.WorkItemID)
			if err != nil {
				return nil
			}
			if wi.Status == dommsn.WorkItemRunning {
				if err := s.missions.TransitionWorkItemStatus(txCtx, tc, wi.ID, dommsn.WorkItemRunning, dommsn.WorkItemReady, now); err != nil {
					return err
				}
				rep.RecoveredWorkItems = append(rep.RecoveredWorkItems, wi.ID)
			}
			if ex, err := s.missions.FindExecution(txCtx, tc, l.ExecutionID); err == nil && ex.Status == dommsn.ExecutionRunning {
				ex.Status = dommsn.ExecutionFailed
				ex.ErrorMessage = "worker lease expired; recovered for retry"
				ex.FinishedAt = &now
				ex.SealedAt = &now
				ex.UpdatedAt = now
				_ = s.missions.SealExecution(txCtx, tc, ex, dommsn.ExecutionRunning)
			}
			return s.leases.Release(txCtx, tc, l.WorkItemID, l.LeaseOwner)
		})
		if err != nil {
			return rep, err
		}
	}
	return rep, nil
}

func (s *Service) recordMissingArtifactsInLedger(ctx context.Context, tc tenancy.TenantContext, runID string, now time.Time) error {
	arts, err := s.artifacts.ListByRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	existingEvd, err := s.evidence.ListEvidenceByRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	recordedArts := make(map[string]bool)
	for _, e := range existingEvd {
		if e.RecordType == domgov.EvidenceArtifactCreated {
			recordedArts[e.RecordID] = true
		}
	}
	for _, art := range arts {
		if recordedArts[art.ID] {
			continue
		}
		artHash, artCanonical, err := shared.PayloadHash(map[string]any{
			"artifact_id":    art.ID,
			"execution_id":   art.ExecutionID,
			"name":           art.Name,
			"storage_path":   art.StoragePath,
			"content_sha256": art.ContentSHA256,
			"size_bytes":     art.SizeBytes,
		})
		if err != nil {
			return err
		}
		if err := s.appendEvidence(ctx, tc, runID, domgov.EvidenceArtifactCreated, art.ID, artCanonical, artHash, now); err != nil {
			return err
		}
	}
	return nil
}

// LeaseTTL is the default worker execution lease window before crash takeover.
const LeaseTTL = 90 * time.Second

// RetryFailedWorkItem performs a controlled human retry: WorkItem failed→ready (new Execution),
// MissionRun/Mission failed→running, then re-executes the item and continues remaining pending/ready items (V1.3-T4).
func (s *Service) RetryFailedWorkItem(ctx context.Context, tc tenancy.TenantContext, workItemID string) (dommsn.WorkItem, error) {
	if !tc.Role.CanWriteResources() {
		return dommsn.WorkItem{}, shared.ErrForbidden
	}
	wi, err := s.missions.FindWorkItem(ctx, tc, workItemID)
	if err != nil {
		return dommsn.WorkItem{}, err
	}
	if wi.Status != dommsn.WorkItemFailed {
		return dommsn.WorkItem{}, fmt.Errorf("%w: only failed work items can be retried", shared.ErrInvalidStateTransition)
	}
	run, err := s.missions.FindRun(ctx, tc, wi.MissionRunID)
	if err != nil {
		return dommsn.WorkItem{}, err
	}
	if run.Status != dommsn.RunFailed {
		return dommsn.WorkItem{}, fmt.Errorf("%w: mission run must be failed to retry a work item", shared.ErrInvalidStateTransition)
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return dommsn.WorkItem{}, err
	}
	now := s.clock.NowUTC()
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.TransitionWorkItemStatus(txCtx, tc, wi.ID, dommsn.WorkItemFailed, dommsn.WorkItemReady, now); err != nil {
			return err
		}
		if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunFailed, dommsn.RunRunning, "", now); err != nil {
			return err
		}
		if err := s.missions.TransitionMissionStatus(txCtx, tc, msn.ID, dommsn.MissionFailed, dommsn.MissionRunning, now); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "work_item.retried", "work_item", wi.ID, "success", tc.RequestID, map[string]any{
			"mission_run_id": run.ID,
			"stage_name":     wi.StageName,
		})
	})
	if err != nil {
		return dommsn.WorkItem{}, err
	}

	items, err := s.missions.ListWorkItemsByRun(ctx, tc, run.ID)
	if err != nil {
		return dommsn.WorkItem{}, err
	}
	started := false
	var stepErr string
	for _, item := range items {
		if item.ID == wi.ID {
			started = true
		}
		if !started {
			continue
		}
		cur, err := s.missions.FindWorkItem(ctx, tc, item.ID)
		if err != nil {
			return dommsn.WorkItem{}, err
		}
		if cur.Status == dommsn.WorkItemSucceeded {
			continue
		}
		if cur.Status == dommsn.WorkItemPending {
			if err := s.missions.TransitionWorkItemStatus(ctx, tc, cur.ID, dommsn.WorkItemPending, dommsn.WorkItemReady, s.clock.NowUTC()); err != nil {
				stepErr = err.Error()
				break
			}
		}
		if _, err := s.ExecuteWorkItemStep(ctx, tc, run.ID, cur.ID); err != nil {
			stepErr = err.Error()
			break
		}
	}

	if stepErr != "" {
		_ = s.FinalizeRun(ctx, tc, run.ID, stepErr)
	} else {
		// Prefer final human gate when the workflow template still requires approval.
		needsApproval := false
		approvalStage := "human_approval"
		if run.WorkflowVersionID != "" {
			if tpl, err := s.wfTemplates.FindByID(ctx, tc, run.WorkflowVersionID); err == nil {
				var stages []domwf.StageSpec
				_ = json.Unmarshal([]byte(tpl.StagesJSON), &stages)
				for _, st := range stages {
					if st.RequiresApproval {
						needsApproval = true
						approvalStage = st.Name
						break
					}
				}
			}
		}
		if needsApproval {
			_, _ = s.RequestApproval(ctx, tc, run.ID, approvalStage, "", true)
		} else {
			_ = s.FinalizeRun(ctx, tc, run.ID, "")
		}
	}
	return s.missions.FindWorkItem(ctx, tc, workItemID)
}

func (s *Service) dispatchWebhooks(ctx context.Context, tc tenancy.TenantContext, event, runID string, payload map[string]any) {
	endpoints, err := s.gov.ListActiveWebhooksForDispatch(ctx, tc)
	if err != nil || len(endpoints) == 0 {
		return
	}
	if payload == nil {
		payload = map[string]any{}
	}
	payload["event"] = event
	payload["mission_run_id"] = runID
	payload["organization_id"] = tc.OrganizationID
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	for _, ep := range endpoints {
		var events []string
		_ = json.Unmarshal([]byte(ep.EventsJSON), &events)
		subscribed := false
		for _, e := range events {
			if e == event || e == "*" {
				subscribed = true
				break
			}
		}
		if !subscribed {
			continue
		}
		idemKey := fmt.Sprintf("webhook:%s:%s:%s", ep.ID, event, runID)
		if s.sideEffects != nil {
			if _, found, _ := s.sideEffects.Find(ctx, tc.OrganizationID, idemKey); found {
				continue
			}
		}
		plain, err := s.gov.DecryptSecretPlain(ctx, tc, ep.SecretID)
		if err != nil {
			_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "webhook.delivery_failed", "webhook_endpoint", ep.ID, "error", tc.RequestID, map[string]any{
				"event": event, "reason": "secret_decrypt",
			})
			continue
		}
		err = s.webhooks.Dispatch(ctx, ep.URL, plain, event, idemKey, body, false)
		if s.sideEffects != nil {
			status := "confirmed"
			out := "ok"
			if err != nil {
				status = "failed"
				out = err.Error()
			}
			_ = s.sideEffects.Record(ctx, dommsn.SideEffectRecord{
				OrganizationID: tc.OrganizationID,
				IdempotencyKey: idemKey,
				MissionRunID:   runID,
				ExecutionID:    "",
				ToolName:       "webhook.dispatch",
				Status:         status,
				OutputText:     out,
				CreatedAt:      s.clock.NowUTC(),
			})
		}
		if err != nil {
			_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "webhook.delivery_failed", "webhook_endpoint", ep.ID, "error", tc.RequestID, map[string]any{
				"event": event, "reason": err.Error(),
			})
		}
	}
}
