package governance

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	domgov "mosaic/domain/governance"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type UpdateQuotaInput struct {
	MaxMissionCostMicroUSD int64
	DailyModelCalls        int64
	MaxConcurrentMissions  int64
}

type RunVerifier func(ctx context.Context, tc tenancy.TenantContext, runID string) (domgov.RunIntegrityReport, error)

func (s *Service) WithQuotaAndInspector(quotas domgov.QuotaRepository, inspector domgov.IntegrityCheckRepository) {
	s.quotas = quotas
	s.inspector = inspector
}

func (s *Service) GetQuota(ctx context.Context, tc tenancy.TenantContext) (domgov.Quota, error) {
	if !tc.Role.CanRead() {
		return domgov.Quota{}, shared.ErrForbidden
	}
	if s.quotas == nil {
		return domgov.DefaultQuota(tc.OrganizationID, s.clock.NowUTC()), nil
	}
	return s.quotas.GetOrDefault(ctx, tc, s.clock.NowUTC())
}

func (s *Service) UpdateQuota(ctx context.Context, tc tenancy.TenantContext, in UpdateQuotaInput) (domgov.Quota, error) {
	if !tc.Role.CanManageMembers() {
		return domgov.Quota{}, shared.ErrForbidden
	}
	if in.MaxMissionCostMicroUSD <= 0 || in.DailyModelCalls <= 0 || in.MaxConcurrentMissions <= 0 {
		return domgov.Quota{}, fmt.Errorf("%w: all quota limits must be positive integers", shared.ErrInvalidArgument)
	}
	now := s.clock.NowUTC()
	q := domgov.Quota{
		ID:                     shared.NewID(shared.PrefixQuota),
		OrganizationID:         tc.OrganizationID,
		MaxMissionCostMicroUSD: in.MaxMissionCostMicroUSD,
		DailyModelCalls:        in.DailyModelCalls,
		MaxConcurrentMissions:  in.MaxConcurrentMissions,
		UpdatedAt:              now,
	}
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.quotas.Upsert(txCtx, tc, q); err != nil {
			return err
		}
		return s.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "quota.updated", "quota", tc.OrganizationID, "success", tc.RequestID, map[string]any{
			"max_mission_cost_micro_usd": q.MaxMissionCostMicroUSD,
			"daily_model_calls":          q.DailyModelCalls,
			"max_concurrent_missions":    q.MaxConcurrentMissions,
		})
	})
	if err != nil {
		return domgov.Quota{}, err
	}
	return s.quotas.GetOrDefault(ctx, tc, now)
}

// CheckQuota enforces organization daily model call limit, concurrent mission limit,
// and per-mission cost ceiling (AC-10).
func (s *Service) CheckQuota(ctx context.Context, tc tenancy.TenantContext, missionRunID string) error {
	if s.quotas == nil {
		return nil
	}
	now := s.clock.NowUTC()
	q, err := s.quotas.GetOrDefault(ctx, tc, now)
	if err != nil {
		return err
	}
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	usage, err := s.quotas.MeasureUsage(ctx, tc, missionRunID, dayStart)
	if err != nil {
		return err
	}
	if usage.DailyModelCalls >= q.DailyModelCalls {
		return fmt.Errorf("%w: daily model call quota reached (%d/%d)", shared.ErrQuotaExceeded, usage.DailyModelCalls, q.DailyModelCalls)
	}
	if missionRunID == "" && usage.ActiveMissions >= q.MaxConcurrentMissions {
		return fmt.Errorf("%w: concurrent mission limit reached (%d/%d)", shared.ErrQuotaExceeded, usage.ActiveMissions, q.MaxConcurrentMissions)
	}
	if missionRunID != "" && usage.MissionRunCostMicro >= q.MaxMissionCostMicroUSD {
		return fmt.Errorf("%w: mission cost limit reached (%d/%d micro-USD)", shared.ErrQuotaExceeded, usage.MissionRunCostMicro, q.MaxMissionCostMicroUSD)
	}
	return nil
}

// StartInspectionInput carries the caller-tunable sweep knobs; all values are normalised.
type StartInspectionInput struct {
	BatchSize     int
	SleepMS       int
	MaxDurationMS int
}

func normaliseInspection(in StartInspectionInput) StartInspectionInput {
	if in.BatchSize <= 0 {
		in.BatchSize = 25
	}
	if in.BatchSize > 50 {
		in.BatchSize = 50
	}
	if in.SleepMS <= 0 {
		in.SleepMS = 200 // ARCHITECTURE §7.2 rate limit default (audit P1-7)
	}
	if in.MaxDurationMS <= 0 {
		in.MaxDurationMS = domgov.DefaultInspectionMaxDurationMS
	}
	if in.MaxDurationMS > domgov.MaxInspectionMaxDurationMS {
		in.MaxDurationMS = domgov.MaxInspectionMaxDurationMS
	}
	return in
}

// StartIntegrityInspection does request-scoped work only: permission check, validation, a `queued`
// row and one Job dispatch (ARCHITECTURE.md §7.2, red line 9). The sweep itself runs on the Worker.
func (s *Service) StartIntegrityInspection(ctx context.Context, tc tenancy.TenantContext, in StartInspectionInput) (domgov.IntegrityCheckRun, error) {
	if !tc.Role.CanViewAuditLogs() {
		return domgov.IntegrityCheckRun{}, shared.ErrForbidden
	}
	if s.inspector == nil {
		return domgov.IntegrityCheckRun{}, fmt.Errorf("%w: integrity inspector not configured", shared.ErrInvalidArgument)
	}
	if s.jobs == nil || s.inspJob == nil {
		return domgov.IntegrityCheckRun{}, fmt.Errorf("%w: job dispatcher not configured", shared.ErrInvalidArgument)
	}
	in = normaliseInspection(in)

	now := s.clock.NowUTC()
	run := domgov.IntegrityCheckRun{
		ID:             shared.NewID(shared.PrefixIntegrityCheck),
		OrganizationID: tc.OrganizationID,
		Status:         domgov.CheckStatusQueued,
		BatchSize:      in.BatchSize,
		SleepMS:        in.SleepMS,
		MaxDurationMS:  in.MaxDurationMS,
		IssuesJSON:     "[]",
		CreatedAt:      now,
	}
	if err := s.inspector.SaveCheckRun(ctx, tc, run); err != nil {
		return domgov.IntegrityCheckRun{}, err
	}
	if _, err := s.jobs.Dispatch(ctx, s.inspJob.NewIntegrityInspectionJob(tc, run.ID)); err != nil {
		run.Status = domgov.CheckStatusFailed
		run.IssuesJSON = fmt.Sprintf(`[{"error":%q}]`, err.Error())
		run.FinishedAt = s.clock.NowUTC()
		_ = s.inspector.SaveCheckRun(ctx, tc, run)
		return domgov.IntegrityCheckRun{}, fmt.Errorf("integrity inspection dispatch: %w", err)
	}
	return run, nil
}

// GetIntegrityCheck returns one sweep for polling (tenant-scoped).
func (s *Service) GetIntegrityCheck(ctx context.Context, tc tenancy.TenantContext, id string) (domgov.IntegrityCheckRun, error) {
	if !tc.Role.CanViewAuditLogs() {
		return domgov.IntegrityCheckRun{}, shared.ErrForbidden
	}
	if s.inspector == nil {
		return domgov.IntegrityCheckRun{}, fmt.Errorf("%w: integrity inspector not configured", shared.ErrInvalidArgument)
	}
	return s.inspector.FindCheckRun(ctx, tc, id)
}

// ExecuteIntegrityInspection is the Worker entry point: a rate-limited read-only sweep that
// persists progress per batch and stops at max_duration_ms with status `aborted`
// (ARCHITECTURE.md §7.2, AC-07).
func (s *Service) ExecuteIntegrityInspection(ctx context.Context, tc tenancy.TenantContext, checkID string, verify RunVerifier) error {
	if s.inspector == nil {
		return fmt.Errorf("%w: integrity inspector not configured", shared.ErrInvalidArgument)
	}
	run, err := s.inspector.FindCheckRun(ctx, tc, checkID)
	if err != nil {
		return err
	}
	if run.IsTerminal() {
		return nil // idempotent retry after a lease re-delivery
	}
	in := normaliseInspection(StartInspectionInput{BatchSize: run.BatchSize, SleepMS: run.SleepMS, MaxDurationMS: run.MaxDurationMS})
	run.BatchSize, run.SleepMS, run.MaxDurationMS = in.BatchSize, in.SleepMS, in.MaxDurationMS

	if run.StartedAt.IsZero() {
		run.StartedAt = s.clock.NowUTC()
	}
	deadline := run.StartedAt.Add(time.Duration(run.MaxDurationMS) * time.Millisecond)
	run.Status = domgov.CheckStatusRunning
	if err := s.inspector.SaveCheckRun(ctx, tc, run); err != nil {
		return err
	}

	var issues []map[string]any
	if run.IssuesJSON != "" && run.IssuesJSON != "[]" {
		_ = json.Unmarshal([]byte(run.IssuesJSON), &issues)
	}

	afterID := run.ScanCursor
	for {
		if err := ctx.Err(); err != nil {
			return s.finishInspection(ctx, tc, &run, domgov.CheckStatusFailed, issues, err)
		}
		if s.clock.NowUTC().After(deadline) {
			// Wall-clock budget reached: keep what was verified, mark aborted.
			return s.finishInspection(ctx, tc, &run, domgov.CheckStatusAborted, issues, nil)
		}
		ids, err := s.inspector.ListRunIDsBatch(ctx, tc, afterID, in.BatchSize)
		if err != nil {
			return s.finishInspection(ctx, tc, &run, domgov.CheckStatusFailed, issues, err)
		}
		if len(ids) == 0 {
			status := domgov.CheckStatusCompleted
			if run.TamperedRuns > 0 {
				status = domgov.CheckStatusTampered
			}
			return s.finishInspection(ctx, tc, &run, status, issues, nil)
		}
		for _, runID := range ids {
			report, verifyErr := verify(ctx, tc, runID)
			if verifyErr != nil {
				run.TamperedRuns++
				issues = append(issues, map[string]any{"mission_run_id": runID, "issues": []string{verifyErr.Error()}})
			} else if report.Verified {
				run.VerifiedRuns++
			} else {
				run.TamperedRuns++
				issues = append(issues, map[string]any{"mission_run_id": runID, "issues": report.Issues})
			}
			run.CheckedRuns++
			afterID = runID
		}
		run.ScanCursor = afterID
		// Progress checkpoint so polling clients see live counters.
		if err := s.inspector.SaveCheckRun(ctx, tc, run); err != nil {
			return err
		}
		if len(ids) < in.BatchSize {
			status := domgov.CheckStatusCompleted
			if run.TamperedRuns > 0 {
				status = domgov.CheckStatusTampered
			}
			return s.finishInspection(ctx, tc, &run, status, issues, nil)
		}
		select {
		case <-time.After(time.Duration(in.SleepMS) * time.Millisecond):
		case <-ctx.Done():
			return s.finishInspection(ctx, tc, &run, domgov.CheckStatusFailed, issues, ctx.Err())
		}
	}
}

func (s *Service) finishInspection(ctx context.Context, tc tenancy.TenantContext, run *domgov.IntegrityCheckRun, status string, issues []map[string]any, cause error) error {
	if issues == nil {
		issues = []map[string]any{}
	}
	if cause != nil {
		issues = append(issues, map[string]any{"error": cause.Error()})
	}
	_, issuesRaw, _ := shared.PayloadHash(issues)

	finished := s.clock.NowUTC()
	run.Status = status
	run.FinishedAt = finished
	run.IssuesJSON = string(issuesRaw)

	// Progress writes are not request-scoped here; persist even if the job context was cancelled.
	persistCtx := context.WithoutCancel(ctx)
	err := s.inspector.SaveCheckRun(persistCtx, tc, *run)
	if err != nil {
		return err
	}
	if run.TamperedRuns > 0 {
		return s.AppendAuditLog(persistCtx, tc.OrganizationID, tc.UserID, "integrity.tampering_detected", "integrity_check_run", run.ID, "alert", tc.RequestID, map[string]any{
			"checked_runs":  run.CheckedRuns,
			"tampered_runs": run.TamperedRuns,
		})
	}
	if status == domgov.CheckStatusAborted {
		return s.AppendAuditLog(persistCtx, tc.OrganizationID, tc.UserID, "integrity.inspection_aborted", "integrity_check_run", run.ID, "success", tc.RequestID, map[string]any{
			"checked_runs":    run.CheckedRuns,
			"max_duration_ms": run.MaxDurationMS,
		})
	}
	return cause
}

func (s *Service) ListIntegrityChecks(ctx context.Context, tc tenancy.TenantContext, limit int) ([]domgov.IntegrityCheckRun, error) {
	if !tc.Role.CanViewAuditLogs() {
		return nil, shared.ErrForbidden
	}
	return s.inspector.ListCheckRuns(ctx, tc, limit)
}
