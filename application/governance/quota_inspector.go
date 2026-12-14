package governance

import (
	"context"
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

// RunIntegrityInspection performs a rate-limited read-only sweep over organization MissionRuns
// so SQLite normal write traffic is not starved (ARCHITECTURE.md §7.2, AC-07).
func (s *Service) RunIntegrityInspection(ctx context.Context, tc tenancy.TenantContext, batchSize int, sleepMS int, verify RunVerifier) (domgov.IntegrityCheckRun, error) {
	if !tc.Role.CanViewAuditLogs() {
		return domgov.IntegrityCheckRun{}, shared.ErrForbidden
	}
	if batchSize <= 0 {
		batchSize = 25
	}
	if batchSize > 50 {
		batchSize = 50
	}
	if sleepMS <= 0 {
		sleepMS = 200 // ARCHITECTURE §7.2 rate limit default (audit P1-7)
	}

	startedAt := s.clock.NowUTC()
	checked, verified, tampered := 0, 0, 0
	var allIssues []map[string]any

	afterID := ""
	for {
		if err := ctx.Err(); err != nil {
			return domgov.IntegrityCheckRun{}, err
		}
		ids, err := s.inspector.ListRunIDsBatch(ctx, tc, afterID, batchSize)
		if err != nil {
			return domgov.IntegrityCheckRun{}, err
		}
		if len(ids) == 0 {
			break
		}
		for _, runID := range ids {
			report, err := verify(ctx, tc, runID)
			if err != nil {
				tampered++
				allIssues = append(allIssues, map[string]any{"mission_run_id": runID, "issues": []string{err.Error()}})
			} else if report.Verified {
				verified++
			} else {
				tampered++
				allIssues = append(allIssues, map[string]any{"mission_run_id": runID, "issues": report.Issues})
			}
			checked++
			afterID = runID
		}
		if len(ids) < batchSize {
			break
		}
		if sleepMS > 0 {
			select {
			case <-time.After(time.Duration(sleepMS) * time.Millisecond):
			case <-ctx.Done():
				return domgov.IntegrityCheckRun{}, ctx.Err()
			}
		}
	}

	finishedAt := s.clock.NowUTC()
	status := "completed"
	if tampered > 0 {
		status = "tampered"
	}
	if allIssues == nil {
		allIssues = []map[string]any{}
	}
	_, issuesRaw, _ := shared.PayloadHash(allIssues)

	run := domgov.IntegrityCheckRun{
		ID:             shared.NewID(shared.PrefixIntegrityCheck),
		OrganizationID: tc.OrganizationID,
		Status:         status,
		CheckedRuns:    checked,
		VerifiedRuns:   verified,
		TamperedRuns:   tampered,
		BatchSize:      batchSize,
		SleepMS:        sleepMS,
		IssuesJSON:     string(issuesRaw),
		StartedAt:      startedAt,
		FinishedAt:     finishedAt,
		CreatedAt:      finishedAt,
	}

	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.inspector.SaveCheckRun(txCtx, tc, run); err != nil {
			return err
		}
		if tampered > 0 {
			return s.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "integrity.tampering_detected", "integrity_check_run", run.ID, "alert", tc.RequestID, map[string]any{
				"checked_runs":  checked,
				"tampered_runs": tampered,
			})
		}
		return nil
	})
	if err != nil {
		return domgov.IntegrityCheckRun{}, err
	}
	return run, nil
}

func (s *Service) ListIntegrityChecks(ctx context.Context, tc tenancy.TenantContext, limit int) ([]domgov.IntegrityCheckRun, error) {
	if !tc.Role.CanViewAuditLogs() {
		return nil, shared.ErrForbidden
	}
	return s.inspector.ListCheckRuns(ctx, tc, limit)
}
