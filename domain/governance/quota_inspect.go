package governance

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

// Quota controls per-organization cost and execution limits (PRD.md §6.5, AC-10).
type Quota struct {
	ID                     string    `json:"id"`
	OrganizationID         string    `json:"organization_id"`
	MaxMissionCostMicroUSD int64     `json:"max_mission_cost_micro_usd"`
	DailyModelCalls        int64     `json:"daily_model_calls"`
	MaxConcurrentMissions  int64     `json:"max_concurrent_missions"`
	UpdatedAt              time.Time `json:"updated_at"`
}

func DefaultQuota(orgID string, now time.Time) Quota {
	return Quota{
		OrganizationID:         orgID,
		MaxMissionCostMicroUSD: 50_000_000, // $50.00 in micro-USD
		DailyModelCalls:        1000,
		MaxConcurrentMissions:  5,
		UpdatedAt:              now,
	}
}

type QuotaUsageSnapshot struct {
	DailyModelCalls     int64
	ActiveMissions      int64
	MissionRunCostMicro int64
}

type QuotaRepository interface {
	GetOrDefault(ctx context.Context, tc tenancy.TenantContext, now time.Time) (Quota, error)
	Upsert(ctx context.Context, tc tenancy.TenantContext, q Quota) error
	MeasureUsage(ctx context.Context, tc tenancy.TenantContext, missionRunID string, dayStartUTC time.Time) (QuotaUsageSnapshot, error)
}
