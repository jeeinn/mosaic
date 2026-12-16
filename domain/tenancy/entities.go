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
	Locale       string    `json:"locale"`
	Timezone     string    `json:"timezone"`
	Appearance   string    `json:"appearance"`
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
	Status         string      `json:"status"`
	CreatedAt      time.Time   `json:"created_at"`
	UpdatedAt      time.Time   `json:"updated_at"`
}

// Project lifecycle (archive flag, not the execution state machine).
const (
	ProjectStatusActive   = "active"
	ProjectStatusArchived = "archived"
)

// ProjectRepo is a repository linked to a project (DOMAIN-MODEL.md §4.1a).
// V1.4-B prefers SSH CloneURL + DeployCredentialID; SecretID remains for legacy HTTPS read-only.
type ProjectRepo struct {
	ID                 string    `json:"id"`
	OrganizationID     string    `json:"organization_id"`
	ProjectID          string    `json:"project_id"`
	CloneURL           string    `json:"clone_url"`
	SecretID           string    `json:"secret_id,omitempty"`
	DeployCredentialID string    `json:"deploy_credential_id,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

// DeployCredentialScope identifies where an SSH deploy key applies.
type DeployCredentialScope string

const (
	DeployScopeProject   DeployCredentialScope = "project"
	DeployScopeWorkspace DeployCredentialScope = "workspace"
)

// DeployCredential stores public SSH deploy-key metadata; private key lives in secrets.
type DeployCredential struct {
	ID              string                `json:"id"`
	OrganizationID  string                `json:"organization_id"`
	ScopeType       DeployCredentialScope `json:"scope_type"`
	ScopeID         string                `json:"scope_id"`
	Name            string                `json:"name"`
	PublicKey       string                `json:"public_key"`
	Fingerprint     string                `json:"fingerprint"`
	SecretID        string                `json:"-"`
	HostFingerprint string                `json:"host_fingerprint,omitempty"`
	Status          string                `json:"status"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

// DeployCredentialDTO is the whitelist API shape (never includes private key material).
type DeployCredentialDTO struct {
	ID              string `json:"id"`
	ScopeType       string `json:"scope_type"`
	ScopeID         string `json:"scope_id"`
	Name            string `json:"name"`
	PublicKey       string `json:"public_key"`
	Fingerprint     string `json:"fingerprint"`
	HostFingerprint string `json:"host_fingerprint,omitempty"`
	Status          string `json:"status"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
}

func (d DeployCredential) ToDTO() DeployCredentialDTO {
	return DeployCredentialDTO{
		ID:              d.ID,
		ScopeType:       string(d.ScopeType),
		ScopeID:         d.ScopeID,
		Name:            d.Name,
		PublicKey:       d.PublicKey,
		Fingerprint:     d.Fingerprint,
		HostFingerprint: d.HostFingerprint,
		Status:          d.Status,
		CreatedAt:       d.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
		UpdatedAt:       d.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
	}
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
	LeadAgentID    string
	PayloadHash    string
	CreatedAt      time.Time
}

// DefaultWorkflowSeed holds the auto-provisioned WorkflowTemplate + first WorkflowVersion.
// Without it the 「新建任务」wizard has no selectable workflow and the first-run path dead-ends
// (audit U-1: zero-config promise requires a runnable default flow).
type DefaultWorkflowSeed struct {
	TemplateID     string
	VersionID      string
	OrganizationID string
	SeedKey        string
	KnownNames     []string
	Name           string
	Description    string
	StagesRaw      string
	PayloadHash    string
	CreatedAt      time.Time
}

type UserRepository interface {
	Create(ctx context.Context, user User) error
	FindByEmail(ctx context.Context, email string) (User, error)
	FindByID(ctx context.Context, id string) (User, error)
	UpdateLocale(ctx context.Context, userID, locale string, updatedAt time.Time) error
	UpdatePreferences(ctx context.Context, userID, locale, timezone, appearance string, updatedAt time.Time) error
}

type TenancyRepository interface {
	// Bootstrap / Auto-Provision
	FindBootstrapState(ctx context.Context, userID string) (BootstrapState, bool, error)
	InsertBootstrapBundle(ctx context.Context, org Organization, member OrganizationMember, ws Workspace, proj Project, agent DefaultAgentSeed, team DefaultTeamSeed, workflow DefaultWorkflowSeed, state BootstrapState) (created bool, err error)

	// EnsureDefaultWorkflowTemplate inserts the default WorkflowTemplate + Version when the org has
	// none active yet (idempotent backfill for users bootstrapped before workflows were provisioned).
	EnsureDefaultWorkflowTemplate(ctx context.Context, seed DefaultWorkflowSeed) (created bool, err error)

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
	UpdateWorkspaceName(ctx context.Context, tc TenantContext, workspaceID, name string, updatedAt time.Time) error
	ListWorkspaces(ctx context.Context, tc TenantContext) ([]Workspace, error)
	CreateProject(ctx context.Context, tc TenantContext, proj Project) error
	FindProject(ctx context.Context, tc TenantContext, projectID string) (Project, error)
	UpdateProject(ctx context.Context, tc TenantContext, projectID, name, description string, updatedAt time.Time) error
	SetProjectStatus(ctx context.Context, tc TenantContext, projectID, status string, updatedAt time.Time) error
	DeleteProject(ctx context.Context, tc TenantContext, projectID string) error
	CountProjectReferences(ctx context.Context, tc TenantContext, projectID string) (int64, error)
	ListProjects(ctx context.Context, tc TenantContext, workspaceID string) ([]Project, error)
	EnsureProjectRepo(ctx context.Context, tc TenantContext, repo ProjectRepo) (ProjectRepo, error)
	ListProjectRepos(ctx context.Context, tc TenantContext, projectID string) ([]ProjectRepo, error)
	FindProjectRepo(ctx context.Context, tc TenantContext, repoID string) (ProjectRepo, error)
	DeleteProjectRepo(ctx context.Context, tc TenantContext, repoID string) error

	CreateDeployCredential(ctx context.Context, tc TenantContext, cred DeployCredential) error
	ListDeployCredentials(ctx context.Context, tc TenantContext, scopeType DeployCredentialScope, scopeID string) ([]DeployCredential, error)
	FindDeployCredential(ctx context.Context, tc TenantContext, id string) (DeployCredential, error)
	FindDefaultDeployCredential(ctx context.Context, tc TenantContext, scopeType DeployCredentialScope, scopeID string) (DeployCredential, bool, error)
	RevokeDeployCredential(ctx context.Context, tc TenantContext, id string, updatedAt time.Time) error
}

// Ensure shared is referenced cleanly for future helpers.
var _ = shared.ErrNotFound
