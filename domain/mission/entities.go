package mission

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

// Mission represents a user goal.
// RED LINE (DOMAIN-MODEL.md §4.1): NEVER add a Mode field. Express solo/Quick Ask via TeamID == nil.
type Mission struct {
	ID                 string        `json:"id"`
	OrganizationID     string        `json:"organization_id"`
	ProjectID          string        `json:"project_id"`
	TeamID             *string       `json:"team_id,omitempty"`
	DefaultAgentID     *string       `json:"default_agent_id,omitempty"`
	WorkflowTemplateID string        `json:"workflow_template_id,omitempty"`
	Title              string        `json:"title"`
	Goal               string        `json:"goal"`
	Status             MissionStatus `json:"status"`
	Version            int           `json:"version"`
	CreatedByUserID    string        `json:"created_by_user_id"`
	CreatedAt          time.Time     `json:"created_at"`
	UpdatedAt          time.Time     `json:"updated_at"`
}

type MissionRun struct {
	ID                string     `json:"id"`
	OrganizationID    string     `json:"organization_id"`
	MissionID         string     `json:"mission_id"`
	Status            RunStatus  `json:"status"`
	Version           int        `json:"version"`
	AgentVersionID    string     `json:"agent_version_id,omitempty"`
	TeamVersionID     string     `json:"team_version_id,omitempty"`
	WorkflowVersionID string     `json:"workflow_version_id,omitempty"`
	ModelProviderID   *string    `json:"model_provider_id,omitempty"`
	Goal              string     `json:"goal,omitempty"`
	Background        string     `json:"background,omitempty"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
	ErrorMessage      string     `json:"error_message,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type WorkItem struct {
	ID             string `json:"id"`
	OrganizationID string `json:"organization_id"`
	MissionRunID   string `json:"mission_run_id"`
	NodeKey        string `json:"node_key,omitempty"`
	StageName      string `json:"stage_name,omitempty"`
	StageRole      string `json:"stage_role,omitempty"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	AgentID        string `json:"agent_id"`
	AgentVersionID string `json:"agent_version_id"`
	// Step is agent, approval, team, dispatch, advice, ruling, or execute.
	Step          string `json:"step,omitempty"`
	DependsOnJSON string `json:"depends_on_json"`
	// ParentNodeKey groups a team lead's child work items under the outer team node.
	ParentNodeKey string `json:"parent_node_key,omitempty"`
	// TeamVersionID is set only on the lead dispatch work item.
	TeamVersionID string `json:"team_version_id,omitempty"`
	// PauseAfter is copied from the outer stage. Team-internal items leave it false.
	PauseAfter bool `json:"pause_after,omitempty"`
	// Round starts at 1. A follow-up or redo inserts a new row.
	Round int `json:"round,omitempty"`
	// SupersedesWorkItemID points at the item this round replaces. The old row stays succeeded.
	SupersedesWorkItemID string         `json:"supersedes_work_item_id,omitempty"`
	Status               WorkItemStatus `json:"status"`
	Version              int            `json:"version"`
	Priority             int            `json:"priority"`
	CreatedAt            time.Time      `json:"created_at"`
	UpdatedAt            time.Time      `json:"updated_at"`
}

// RunControl holds the durable workflow id and the explicit pause token for one run.
type RunControl struct {
	MissionRunID      string
	OrganizationID    string
	DurableWorkflowID string
	PauseWorkItemID   string
	PauseToken        string
	UpdatedAt         time.Time
}

// RunRevision is an Append-Only note for a follow-up or redo. It does not change Mission.Goal.
type RunRevision struct {
	ID               string
	OrganizationID   string
	MissionRunID     string
	Round            int
	Kind             string
	TargetWorkItemID string
	Note             string
	CreatedAt        time.Time
}

type Execution struct {
	ID             string          `json:"id"`
	OrganizationID string          `json:"organization_id"`
	MissionRunID   string          `json:"mission_run_id"`
	WorkItemID     string          `json:"work_item_id"`
	AgentVersionID string          `json:"agent_version_id"`
	ModelProvider  string          `json:"model_provider"`
	ModelName      string          `json:"model_name"`
	Status         ExecutionStatus `json:"status"`
	Version        int             `json:"version"`
	InputJSON      string          `json:"input_json"`
	OutputText     string          `json:"output_text"`
	ToolCallsJSON  string          `json:"tool_calls_json"`
	InputTokens    int64           `json:"input_tokens"`
	OutputTokens   int64           `json:"output_tokens"`
	CostMicroUSD   int64           `json:"cost_micro_usd"`
	ErrorMessage   string          `json:"error_message,omitempty"`
	PayloadHash    string          `json:"payload_hash,omitempty"`
	StartedAt      *time.Time      `json:"started_at,omitempty"`
	FinishedAt     *time.Time      `json:"finished_at,omitempty"`
	SealedAt       *time.Time      `json:"sealed_at,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type Document struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organization_id"`
	ProjectID      string     `json:"project_id"`
	Title          string     `json:"title"`
	Content        string     `json:"content"`
	ArchivedAt     *time.Time `json:"archived_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// DocumentVersion is an immutable snapshot of a project document (DOMAIN-MODEL §6.1b).
type DocumentVersion struct {
	ID              string    `json:"id"`
	OrganizationID  string    `json:"organization_id"`
	DocumentID      string    `json:"document_id"`
	ProjectID       string    `json:"project_id"`
	VersionNumber   int       `json:"version_number"`
	Title           string    `json:"title"`
	Content         string    `json:"content"`
	ContentSHA256   string    `json:"content_sha256"`
	CreatedByUserID string    `json:"created_by_user_id"`
	CreatedAt       time.Time `json:"created_at"`
}

type Artifact struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	ProjectID      string    `json:"project_id"`
	MissionRunID   string    `json:"mission_run_id"`
	ExecutionID    string    `json:"execution_id"`
	Name           string    `json:"name"`
	ArtifactType   string    `json:"artifact_type"`
	MIMEType       string    `json:"mime_type"`
	StoragePath    string    `json:"storage_path"`
	ContentSHA256  string    `json:"content_sha256"`
	SizeBytes      int64     `json:"size_bytes"`
	Version        int       `json:"version"`
	Visibility     string    `json:"visibility"`
	CreatedAt      time.Time `json:"created_at"`
	// Read-model labels (list view only, not stored columns): provenance display.
	MissionTitle string `json:"mission_title,omitempty"`
	ProjectName  string `json:"project_name,omitempty"`
}

// ListMissionsFilter supports paginated mission tables (title/goal search + status).
type ListMissionsFilter struct {
	Query     string
	Status    string
	ProjectID string // optional V1.6-A filter; empty lists every project
	Limit     int
	Offset    int
}

type MissionRepository interface {
	CreateMissionBundle(ctx context.Context, tc tenancy.TenantContext, m Mission, run MissionRun, wi WorkItem, exe Execution) error
	CreateMission(ctx context.Context, tc tenancy.TenantContext, m Mission) error
	CreateTeamMissionAndRun(ctx context.Context, tc tenancy.TenantContext, m Mission, run MissionRun) error
	CreateRun(ctx context.Context, tc tenancy.TenantContext, run MissionRun) error
	CreateWorkItems(ctx context.Context, tc tenancy.TenantContext, items []WorkItem) error
	CreateExecution(ctx context.Context, tc tenancy.TenantContext, exe Execution) error
	FindMission(ctx context.Context, tc tenancy.TenantContext, missionID string) (Mission, error)
	UpdateProject(ctx context.Context, tc tenancy.TenantContext, missionID, projectID string, updatedAt time.Time) error
	ListMissions(ctx context.Context, tc tenancy.TenantContext, limit int) ([]Mission, error)
	ListMissionsPage(ctx context.Context, tc tenancy.TenantContext, f ListMissionsFilter) ([]Mission, int, error)
	TransitionMissionStatus(ctx context.Context, tc tenancy.TenantContext, missionID string, from, to MissionStatus, updatedAt time.Time) error

	UpdateRunText(ctx context.Context, tc tenancy.TenantContext, runID, goal, background string, ts time.Time) error
	FindRun(ctx context.Context, tc tenancy.TenantContext, runID string) (MissionRun, error)
	FindLatestRunByMission(ctx context.Context, tc tenancy.TenantContext, missionID string) (MissionRun, error)
	TransitionRunStatus(ctx context.Context, tc tenancy.TenantContext, runID string, from, to RunStatus, errMsg string, ts time.Time) error

	FindWorkItem(ctx context.Context, tc tenancy.TenantContext, workItemID string) (WorkItem, error)
	ListWorkItemsByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]WorkItem, error)
	TransitionWorkItemStatus(ctx context.Context, tc tenancy.TenantContext, workItemID string, from, to WorkItemStatus, updatedAt time.Time) error
	UpdateWorkItemDepends(ctx context.Context, tc tenancy.TenantContext, workItemID, dependsJSON string, updatedAt time.Time) error
	UpsertRunControl(ctx context.Context, tc tenancy.TenantContext, ctrl RunControl) error
	FindRunControl(ctx context.Context, tc tenancy.TenantContext, runID string) (RunControl, bool, error)
	InsertRunRevision(ctx context.Context, tc tenancy.TenantContext, rev RunRevision) error
	CountRunRevisions(ctx context.Context, tc tenancy.TenantContext, runID, kind string) (int, error)

	FindExecution(ctx context.Context, tc tenancy.TenantContext, executionID string) (Execution, error)
	ListExecutionsByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]Execution, error)
	MarkExecutionRunning(ctx context.Context, tc tenancy.TenantContext, executionID string, provider, modelName string, startedAt time.Time) error
	SealExecution(ctx context.Context, tc tenancy.TenantContext, exe Execution, from ExecutionStatus) error
}

type DocumentRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, doc Document) error
	FindByID(ctx context.Context, tc tenancy.TenantContext, docID string) (Document, error)
	Search(ctx context.Context, tc tenancy.TenantContext, projectID, query string, includeArchived bool, limit int) ([]Document, error)
	Update(ctx context.Context, tc tenancy.TenantContext, docID, title, content string, updatedAt time.Time) error
	Archive(ctx context.Context, tc tenancy.TenantContext, docID string, archivedAt time.Time) error
	NextVersionNumber(ctx context.Context, tc tenancy.TenantContext, docID string) (int, error)
	AppendVersion(ctx context.Context, tc tenancy.TenantContext, version DocumentVersion) error
	ListVersions(ctx context.Context, tc tenancy.TenantContext, docID string) ([]DocumentVersion, error)
	FindVersion(ctx context.Context, tc tenancy.TenantContext, docID string, versionNumber int) (DocumentVersion, error)
}

type ArtifactRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, art Artifact) error
	ListByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]Artifact, error)
	ListByOrg(ctx context.Context, tc tenancy.TenantContext, projectID, query string, limit int) ([]Artifact, error)
	FindByID(ctx context.Context, tc tenancy.TenantContext, artifactID string) (Artifact, error)
	UpdateProjectByMission(ctx context.Context, tc tenancy.TenantContext, missionID, projectID string) error
}
