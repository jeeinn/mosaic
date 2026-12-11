package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"time"

	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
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

// RequestApproval creates a pending Human Gate Approval bound to RunSnapshot and pauses
// Mission + MissionRun into waiting_approval via CAS (AC-06).
func (s *Service) RequestApproval(ctx context.Context, tc tenancy.TenantContext, runID, stageName, wfToken string, isFinalGate bool) (dommsn.Approval, error) {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return dommsn.Approval{}, err
	}
	snap, err := s.evidence.FindRunSnapshot(ctx, tc, runID)
	if err != nil {
		return dommsn.Approval{}, err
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
		RequestedReason: fmt.Sprintf("Human approval required at stage %q", stageName),
		SnapshotHash:    snap.ConfigSnapshotHash,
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
		"approval_id":   apr.ID,
		"mission_run_id": apr.MissionRunID,
		"stage_name":    apr.StageName,
		"decision":      string(dec),
		"decided_by":    tc.UserID,
		"decision_note": note,
		"snapshot_hash": apr.SnapshotHash,
		"decided_at":    now.Format("2006-01-02T15:04:05.000Z"),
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
		if err := s.missions.TransitionMissionStatus(txCtx, tc, msn.ID, msn.Status, dommsn.MissionCancelled, now); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "mission_run.cancelled", "mission_run", run.ID, "cancelled", tc.RequestID, nil)
	})
	if err != nil {
		return dommsn.MissionRun{}, err
	}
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
