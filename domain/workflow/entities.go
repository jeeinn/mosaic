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
	// StageRole drives legacy prompt style. Name is display-only.
	// Explicit Env, when set, decides clone, sandbox, and push instead of the role.
	StageRole string `json:"stage_role,omitempty"`
	// Env is the platform preparation for this stage. Nil means a legacy stage:
	// develop and test roles still clone and prepare a sandbox.
	Env *StageEnv `json:"env,omitempty"`
	// DependsOn names other stages in the same version (ARCHITECTURE.md §4.3b, P2-1).
	// An entirely empty set across the version keeps the legacy linear chain.
	DependsOn []string `json:"depends_on,omitempty"`
}

// StageEnv is platform preparation. It is not the agent's tool allowlist.
// Keys stay on the registered project repository.
type StageEnv struct {
	CloneRepo         bool `json:"clone_repo"`
	Sandbox           bool `json:"sandbox"`
	PushAfterApproval bool `json:"push_after_approval"`
}

// NeedsClone reports whether the platform must clone project repositories before the agent runs.
func (e StageEnv) NeedsClone() bool {
	return e.CloneRepo || e.Sandbox
}

// PushPolicy reports whether any stage stored an explicit environment, and whether push is allowed.
// Legacy stages with a nil Env do not opt in or out.
func PushPolicy(stages []StageSpec) (explicit bool, allowed bool) {
	for _, st := range stages {
		if st.Env == nil {
			continue
		}
		explicit = true
		if st.Env.PushAfterApproval {
			allowed = true
		}
	}
	return explicit, allowed
}

// Stage roles select legacy prompt style. Renaming a stage must never change behaviour.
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

// ResolveStageRole uses only the explicit role. The stage name is display text and never
// changes execution semantics.
func ResolveStageRole(role, _ string) string {
	if r := strings.ToLower(strings.TrimSpace(role)); r != "" {
		return r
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
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	StagesJSON     string    `json:"stages_json"`
	SeedKey        string    `json:"seed_key,omitempty"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type PlanNode struct {
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Stage       string   `json:"stage"`
	Role        string   `json:"role,omitempty"`
	AgentID     string   `json:"agent_id"`
	TeamID      string   `json:"team_id,omitempty"`
	PauseAfter  bool     `json:"pause_after,omitempty"`
	DependsOn   []string `json:"depends_on"`
	Priority    int      `json:"priority"`
}

type MissionPlan struct {
	Nodes []PlanNode `json:"nodes"`
}

type WorkflowRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, tpl Template) error
	Update(ctx context.Context, tc tenancy.TenantContext, tpl Template) error
	SetStatus(ctx context.Context, tc tenancy.TenantContext, templateID, status string, updatedAt time.Time) error
	FindByID(ctx context.Context, tc tenancy.TenantContext, templateID string) (Template, error)
	List(ctx context.Context, tc tenancy.TenantContext) ([]Template, error)
	FindBySeedKey(ctx context.Context, tc tenancy.TenantContext, seedKey string) (Template, bool, error)
	StampSeedKeyByNames(ctx context.Context, tc tenancy.TenantContext, seedKey string, knownNames []string) (Template, bool, error)
}
