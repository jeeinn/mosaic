package workflow

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

type StageSpec struct {
	Name             string `json:"name"`
	Required         bool   `json:"required"`
	RequiresApproval bool   `json:"requires_approval"`
}

type Template struct {
	ID               string    `json:"id"`
	OrganizationID   string    `json:"organization_id"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	CurrentVersionID string    `json:"current_version_id"`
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
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Stage       string   `json:"stage"`
	AgentID     string   `json:"agent_id"`
	DependsOn   []string `json:"depends_on"`
	Priority    int      `json:"priority"`
}

type MissionPlan struct {
	Nodes []PlanNode `json:"nodes"`
}

type WorkflowRepository interface {
	CreateWithVersion(ctx context.Context, tc tenancy.TenantContext, tpl Template, v Version) error
	AppendVersion(ctx context.Context, tc tenancy.TenantContext, templateID, name, description string, v Version, updatedAt time.Time) error
	FindByID(ctx context.Context, tc tenancy.TenantContext, templateID string) (Template, error)
	List(ctx context.Context, tc tenancy.TenantContext) ([]Template, error)
	FindVersionByID(ctx context.Context, tc tenancy.TenantContext, versionID string) (Version, error)
	ListVersions(ctx context.Context, tc tenancy.TenantContext, templateID string) ([]Version, error)
}
