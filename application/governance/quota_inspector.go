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

func (s *Service) WithQuota(quotas domgov.QuotaRepository) {
	s.quotas = quotas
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
