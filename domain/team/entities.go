package team

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

type MemberSpec struct {
	AgentID        string `json:"agent_id"`
	Responsibility string `json:"responsibility"`
	Enabled        bool   `json:"enabled"`
}

const (
	StatusActive   = "active"
	StatusArchived = "archived"
)

type Team struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	WorkspaceID    string    `json:"workspace_id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	MembersJSON    string    `json:"members_json"`
	LeadAgentID    string    `json:"lead_agent_id"`
	SeedKey        string    `json:"seed_key,omitempty"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type TeamRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, t Team) error
	Update(ctx context.Context, tc tenancy.TenantContext, t Team) error
	SetStatus(ctx context.Context, tc tenancy.TenantContext, teamID, status string, updatedAt time.Time) error
	FindByID(ctx context.Context, tc tenancy.TenantContext, teamID string) (Team, error)
	List(ctx context.Context, tc tenancy.TenantContext) ([]Team, error)
	ListByProject(ctx context.Context, tc tenancy.TenantContext, projectID string) ([]Team, error)
	FindBySeedKey(ctx context.Context, tc tenancy.TenantContext, seedKey string) (Team, bool, error)
	StampSeedKeyByNames(ctx context.Context, tc tenancy.TenantContext, seedKey string, knownNames []string) (Team, bool, error)
	LinkProject(ctx context.Context, tc tenancy.TenantContext, projectID, teamID string, createdAt time.Time) error
}
