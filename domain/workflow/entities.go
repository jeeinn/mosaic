package workflow

import (
	"context"
	"strings"
	"time"

	"mosaic/domain/tenancy"
)

const (
	ExecutorAgent = "agent"
	ExecutorTeam  = "team"
)

type StageSpec struct {
	Name             string `json:"name"`
	Required         bool   `json:"required"`
	RequiresApproval bool   `json:"requires_approval"`
	// ExecutorKind is "agent" or "team". Approval stages leave it empty.
	ExecutorKind string `json:"executor_kind,omitempty"`
	AgentID      string `json:"agent_id,omitempty"`
	TeamID       string `json:"team_id,omitempty"`
	// PauseAfter stops the run after this outer stage finishes. Omitted means auto-advance.
	PauseAfter bool `json:"pause_after,omitempty"`
	// StageRole drives execution semantics; Name is display-only (ARCHITECTURE.md §4.3a, P2-2).
	StageRole string `json:"stage_role,omitempty"`
	// DependsOn names other stages in the same version (ARCHITECTURE.md §4.3b, P2-1).
	// An entirely empty set across the version keeps the legacy linear chain.
	DependsOn []string `json:"depends_on,omitempty"`
}

// Stage roles: the single source of stage semantics. Renaming a stage must never change behaviour.
const (
	RolePlanning = "planning"
	RoleResearch = "research"
	RoleReport   = "report"
	RoleWriting  = "writing"
	RoleDevelop  = "develop"
	RoleTest     = "test"
	RoleReview   = "review"
	RoleOther    = "other"
)

// IsValidStageRole reports whether role is one of the supported values ("" is allowed as legacy).
func IsValidStageRole(role string) bool {
	switch role {
	case "", RolePlanning, RoleResearch, RoleReport, RoleWriting, RoleDevelop, RoleTest, RoleReview, RoleOther:
		return true
	}
	return false
}

// ResolveStageRole prefers the explicit role and only falls back to the legacy name mapping when
// the role is empty (historical workflow versions). New versions must set stage_role.
func ResolveStageRole(role, stageName string) string {
	if r := strings.ToLower(strings.TrimSpace(role)); r != "" {
		return r
	}
	switch strings.ToLower(strings.TrimSpace(stageName)) {
	case RoleReport:
		return RoleReport
	case RoleWriting:
		return RoleWriting
	case RoleDevelop:
		return RoleDevelop
	case RoleTest:
		return RoleTest
	case RoleReview:
		return RoleReview
	case RolePlanning:
		return RolePlanning
	case RoleResearch:
		return RoleResearch
	}
	return RoleOther
}

// IsApprovalStage reports whether a stage is a Human Gate; requires_approval wins over the
// legacy human_approval/approval name convention.
func IsApprovalStage(st StageSpec) bool {
	if st.RequiresApproval {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(st.Name)) {
	case "human_approval", "approval":
		return true
	}
	return false
}

const (
	StatusActive   = "active"
	StatusArchived = "archived"
)

type Template struct {
	ID               string    `json:"id"`
	OrganizationID   string    `json:"organization_id"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	CurrentVersionID string    `json:"current_version_id"`
	SeedKey          string    `json:"seed_key,omitempty"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// Version is Append-Only (protected by DB triggers).
type Version struct {
	ID                 string    `json:"id"`
	OrganizationID     string    `json:"organization_id"`
	WorkflowTemplateID string    `json:"workflow_template_id"`
	VersionNumber      int       `json:"version_number"`
	StagesJSON         string    `json:"stages_json"`
	PayloadHash        string    `json:"payload_hash"`
	CreatedAt          time.Time `json:"created_at"`
}

type PlanNode struct {
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	Stage         string   `json:"stage"`
	Role          string   `json:"role,omitempty"`
	AgentID       string   `json:"agent_id"`
	TeamID        string   `json:"team_id,omitempty"`
	TeamVersionID string   `json:"team_version_id,omitempty"`
	PauseAfter    bool     `json:"pause_after,omitempty"`
	DependsOn     []string `json:"depends_on"`
	Priority      int      `json:"priority"`
}

type MissionPlan struct {
	Nodes []PlanNode `json:"nodes"`
}

type WorkflowRepository interface {
	CreateWithVersion(ctx context.Context, tc tenancy.TenantContext, tpl Template, v Version) error
	AppendVersion(ctx context.Context, tc tenancy.TenantContext, templateID, name, description string, v Version, updatedAt time.Time) error
	SetStatus(ctx context.Context, tc tenancy.TenantContext, templateID, status string, updatedAt time.Time) error
	FindByID(ctx context.Context, tc tenancy.TenantContext, templateID string) (Template, error)
	List(ctx context.Context, tc tenancy.TenantContext) ([]Template, error)
	FindBySeedKey(ctx context.Context, tc tenancy.TenantContext, seedKey string) (Template, bool, error)
	StampSeedKeyByNames(ctx context.Context, tc tenancy.TenantContext, seedKey string, knownNames []string) (Template, bool, error)
	FindVersionByID(ctx context.Context, tc tenancy.TenantContext, versionID string) (Version, error)
	ListVersions(ctx context.Context, tc tenancy.TenantContext, templateID string) ([]Version, error)
}
