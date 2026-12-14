package tenancy

import (
	"context"
	"time"

	"mosaic/domain/shared"
)

type ProjectKind string

const (
	ProjectKindGeneral     ProjectKind = "general"
	ProjectKindResearch    ProjectKind = "research"
	ProjectKindContent     ProjectKind = "content"
	ProjectKindDevelopment ProjectKind = "development"
)

func (k ProjectKind) IsValid() bool {
	switch k {
	case ProjectKindGeneral, ProjectKindResearch, ProjectKindContent, ProjectKindDevelopment:
		return true
	default:
		return false
	}
}

func (r Role) IsValid() bool {
	switch r {
	case RoleOwner, RoleAdmin, RoleMember, RoleViewer:
		return true
	default:
		return false
	}
}

func (r Role) CanManageOrg() bool      { return r == RoleOwner }
func (r Role) CanManageMembers() bool  { return r == RoleOwner || r == RoleAdmin }
func (r Role) CanManageSecrets() bool  { return r == RoleOwner || r == RoleAdmin }
func (r Role) CanViewAuditLogs() bool  { return r == RoleOwner || r == RoleAdmin }
func (r Role) CanWriteResources() bool { return r == RoleOwner || r == RoleAdmin || r == RoleMember }
func (r Role) CanRead() bool           { return r.IsValid() }

type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Organization struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Slug            string    `json:"slug"`
	CreatedByUserID string    `json:"created_by_user_id"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type OrganizationMember struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	UserID         string    `json:"user_id"`
	Role           Role      `json:"role"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Workspace struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	Name           string    `json:"name"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Project struct {
	ID             string      `json:"id"`
	OrganizationID string      `json:"organization_id"`
	WorkspaceID    string      `json:"workspace_id"`
	Kind           ProjectKind `json:"kind"`
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

// ProjectRepo is a read-only repository linked to a project (DOMAIN-MODEL.md §4.1a).
// SecretID optionally binds an org Secret used only for read-only HTTPS clone (never plaintext in snapshots).
type ProjectRepo struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	ProjectID      string    `json:"project_id"`
	CloneURL       string    `json:"clone_url"`
	SecretID       string    `json:"secret_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// BootstrapState is the idempotency anchor for first-login auto-provision (DOMAIN-MODEL.md §4.3).
type BootstrapState struct {
	UserID                string    `json:"user_id"`
	DefaultOrganizationID string    `json:"default_organization_id"`
	DefaultWorkspaceID    string    `json:"default_workspace_id"`
	DefaultProjectID      string    `json:"default_project_id"`
	DefaultTeamID         string    `json:"default_team_id"`
	DefaultAgentID        string    `json:"default_agent_id"`
	BootstrappedAt        time.Time `json:"bootstrapped_at"`
}

// DefaultAgentSeed and DefaultTeamSeed hold initial auto-provision entities.
type DefaultAgentSeed struct {
	AgentID         string
	VersionID       string
	OrganizationID  string
	Name            string
	Description     string
	Instructions    string
	ModelName       string
	CapabilitiesRaw string
	PoliciesRaw     string
	PayloadHash     string
	CreatedAt       time.Time
}

type DefaultTeamSeed struct {
	TeamID         string
	VersionID      string
	OrganizationID string
	WorkspaceID    string
	Name           string
	Description    string
	MembersRaw     string
	PayloadHash    string
	CreatedAt      time.Time
}

type UserRepository interface {
	Create(ctx context.Context, user User) error
	FindByEmail(ctx context.Context, email string) (User, error)
	FindByID(ctx context.Context, id string) (User, error)
}

type TenancyRepository interface {
	// Bootstrap / Auto-Provision
	FindBootstrapState(ctx context.Context, userID string) (BootstrapState, bool, error)
	InsertBootstrapBundle(ctx context.Context, org Organization, member OrganizationMember, ws Workspace, proj Project, agent DefaultAgentSeed, team DefaultTeamSeed, state BootstrapState) (created bool, err error)

	// Organizations & Membership
	CreateOrganization(ctx context.Context, org Organization, ownerMember OrganizationMember) error
	ListOrganizationsForUser(ctx context.Context, userID string) ([]Organization, error)
	FindMembership(ctx context.Context, orgID, userID string) (OrganizationMember, error)
	FindMemberByID(ctx context.Context, tc TenantContext, memberID string) (OrganizationMember, error)
	AddMember(ctx context.Context, member OrganizationMember) error
	UpdateMemberRole(ctx context.Context, tc TenantContext, memberID string, role Role, updatedAt time.Time) error
	RemoveMember(ctx context.Context, tc TenantContext, memberID string) error
	ListMembers(ctx context.Context, tc TenantContext) ([]OrganizationMember, error)

	// Workspaces & Projects (strictly tenant-scoped via TenantContext)
	CreateWorkspace(ctx context.Context, tc TenantContext, ws Workspace) error
	ListWorkspaces(ctx context.Context, tc TenantContext) ([]Workspace, error)
	CreateProject(ctx context.Context, tc TenantContext, proj Project) error
	FindProject(ctx context.Context, tc TenantContext, projectID string) (Project, error)
	ListProjects(ctx context.Context, tc TenantContext, workspaceID string) ([]Project, error)
	EnsureProjectRepo(ctx context.Context, tc TenantContext, repo ProjectRepo) (ProjectRepo, error)
	ListProjectRepos(ctx context.Context, tc TenantContext, projectID string) ([]ProjectRepo, error)
	FindProjectRepo(ctx context.Context, tc TenantContext, repoID string) (ProjectRepo, error)
	DeleteProjectRepo(ctx context.Context, tc TenantContext, repoID string) error
}

// Ensure shared is referenced cleanly for future helpers.
var _ = shared.ErrNotFound
