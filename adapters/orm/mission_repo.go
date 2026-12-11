package orm

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go.laravel.com/db"

	"mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

// --- MissionRepository (with Dual-Gate CAS State Transitions) ---

type MissionRepository struct{}

var _ mission.MissionRepository = MissionRepository{}

func (MissionRepository) CreateMissionBundle(ctx context.Context, tc tenancy.TenantContext, m mission.Mission, run mission.MissionRun, wi mission.WorkItem, exe mission.Execution) error {
	if m.OrganizationID != tc.OrganizationID || run.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO missions (id, organization_id, project_id, team_id, default_agent_id, title, goal, status, version, created_by_user_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, tc.OrganizationID, m.ProjectID, m.TeamID, m.DefaultAgentID, m.Title, m.Goal, string(m.Status), m.Version, m.CreatedByUserID, formatUTC(m.CreatedAt), formatUTC(m.UpdatedAt)); err != nil {
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.ErrCrossTenantAccess
		}
		return err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO mission_runs (id, organization_id, mission_id, status, version, agent_version_id, model_provider_id, error_message, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, tc.OrganizationID, run.MissionID, string(run.Status), run.Version, run.AgentVersionID, run.ModelProviderID, run.ErrorMessage, formatUTC(run.CreatedAt), formatUTC(run.UpdatedAt)); err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO work_items (id, organization_id, mission_run_id, title, description, agent_id, agent_version_id, depends_on_json, status, version, priority, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		wi.ID, tc.OrganizationID, wi.MissionRunID, wi.Title, wi.Description, wi.AgentID, wi.AgentVersionID, wi.DependsOnJSON, string(wi.Status), wi.Version, wi.Priority, formatUTC(wi.CreatedAt), formatUTC(wi.UpdatedAt)); err != nil {
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO executions (id, organization_id, mission_run_id, work_item_id, agent_version_id, model_provider, model_name, status, version, input_json, output_text, tool_calls_json, input_tokens, output_tokens, cost_micro_usd, error_message, payload_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		exe.ID, tc.OrganizationID, exe.MissionRunID, exe.WorkItemID, exe.AgentVersionID, exe.ModelProvider, exe.ModelName, string(exe.Status), exe.Version, exe.InputJSON, exe.OutputText, exe.ToolCallsJSON, exe.InputTokens, exe.OutputTokens, exe.CostMicroUSD, exe.ErrorMessage, exe.PayloadHash, formatUTC(exe.CreatedAt), formatUTC(exe.UpdatedAt))
	return err
}

type missionRow struct {
	ID              string  `db:"id"`
	OrganizationID  string  `db:"organization_id"`
	ProjectID       string  `db:"project_id"`
	TeamID          *string `db:"team_id"`
	DefaultAgentID  *string `db:"default_agent_id"`
	Title           string  `db:"title"`
	Goal            string  `db:"goal"`
	Status          string  `db:"status"`
	Version         int64   `db:"version"`
	CreatedByUserID string  `db:"created_by_user_id"`
	CreatedAt       string  `db:"created_at"`
	UpdatedAt       string  `db:"updated_at"`
}

func (r missionRow) toDomain() mission.Mission {
	return mission.Mission{
		ID:              r.ID,
		OrganizationID:  r.OrganizationID,
		ProjectID:       r.ProjectID,
		TeamID:          r.TeamID,
		DefaultAgentID:  r.DefaultAgentID,
		Title:           r.Title,
		Goal:            r.Goal,
		Status:          mission.MissionStatus(r.Status),
		Version:         int(r.Version),
		CreatedByUserID: r.CreatedByUserID,
		CreatedAt:       parseUTC(r.CreatedAt),
		UpdatedAt:       parseUTC(r.UpdatedAt),
	}
}

func (MissionRepository) FindMission(ctx context.Context, tc tenancy.TenantContext, missionID string) (mission.Mission, error) {
	row, err := db.SelectOne[missionRow](ctx,
		`SELECT id, organization_id, project_id, team_id, default_agent_id, title, goal, status, version, created_by_user_id, created_at, updated_at
		 FROM missions WHERE organization_id = ? AND id = ?`, tc.OrganizationID, missionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.Mission{}, shared.ErrNotFound
		}
		return mission.Mission{}, err
	}
	return row.toDomain(), nil
}

func (MissionRepository) ListMissions(ctx context.Context, tc tenancy.TenantContext, limit int) ([]mission.Mission, error) {
	rows, err := db.Select[missionRow](ctx,
		`SELECT id, organization_id, project_id, team_id, default_agent_id, title, goal, status, version, created_by_user_id, created_at, updated_at
		 FROM missions WHERE organization_id = ? ORDER BY id DESC LIMIT ?`, tc.OrganizationID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]mission.Mission, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (MissionRepository) TransitionMissionStatus(ctx context.Context, tc tenancy.TenantContext, missionID string, from, to mission.MissionStatus, updatedAt time.Time) error {
	if err := mission.ValidateMissionTransition(from, to); err != nil {
		return err
	}
	res, err := db.Exec(ctx,
		`UPDATE missions SET status = ?, version = version + 1, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		string(to), formatUTC(updatedAt), tc.OrganizationID, missionID, string(from))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

type runRow struct {
	ID              string  `db:"id"`
	OrganizationID  string  `db:"organization_id"`
	MissionID       string  `db:"mission_id"`
	Status          string  `db:"status"`
	Version         int64   `db:"version"`
	AgentVersionID  string  `db:"agent_version_id"`
	ModelProviderID *string `db:"model_provider_id"`
	StartedAt       *string `db:"started_at"`
	FinishedAt      *string `db:"finished_at"`
	ErrorMessage    string  `db:"error_message"`
	CreatedAt       string  `db:"created_at"`
	UpdatedAt       string  `db:"updated_at"`
}

func (r runRow) toDomain() mission.MissionRun {
	var started, finished *time.Time
	if r.StartedAt != nil && *r.StartedAt != "" {
		t := parseUTC(*r.StartedAt)
		started = &t
	}
	if r.FinishedAt != nil && *r.FinishedAt != "" {
		t := parseUTC(*r.FinishedAt)
		finished = &t
	}
	return mission.MissionRun{
		ID:              r.ID,
		OrganizationID:  r.OrganizationID,
		MissionID:       r.MissionID,
		Status:          mission.RunStatus(r.Status),
		Version:         int(r.Version),
		AgentVersionID:  r.AgentVersionID,
		ModelProviderID: r.ModelProviderID,
		StartedAt:       started,
		FinishedAt:      finished,
		ErrorMessage:    r.ErrorMessage,
		CreatedAt:       parseUTC(r.CreatedAt),
		UpdatedAt:       parseUTC(r.UpdatedAt),
	}
}

func (MissionRepository) FindRun(ctx context.Context, tc tenancy.TenantContext, runID string) (mission.MissionRun, error) {
	row, err := db.SelectOne[runRow](ctx,
		`SELECT id, organization_id, mission_id, status, version, agent_version_id, model_provider_id, started_at, finished_at, error_message, created_at, updated_at
		 FROM mission_runs WHERE organization_id = ? AND id = ?`, tc.OrganizationID, runID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.MissionRun{}, shared.ErrNotFound
		}
		return mission.MissionRun{}, err
	}
	return row.toDomain(), nil
}

func (MissionRepository) TransitionRunStatus(ctx context.Context, tc tenancy.TenantContext, runID string, from, to mission.RunStatus, errMsg string, ts time.Time) error {
	if err := mission.ValidateRunTransition(from, to); err != nil {
		return err
	}
	var res sql.Result
	var err error
	switch to {
	case mission.RunRunning:
		res, err = db.Exec(ctx,
			`UPDATE mission_runs SET status = ?, version = version + 1, started_at = COALESCE(started_at, ?), updated_at = ?
			 WHERE organization_id = ? AND id = ? AND status = ?`,
			string(to), formatUTC(ts), formatUTC(ts), tc.OrganizationID, runID, string(from))
	case mission.RunCompleted, mission.RunFailed, mission.RunCancelled:
		res, err = db.Exec(ctx,
			`UPDATE mission_runs SET status = ?, version = version + 1, error_message = ?, finished_at = ?, updated_at = ?
			 WHERE organization_id = ? AND id = ? AND status = ?`,
			string(to), errMsg, formatUTC(ts), formatUTC(ts), tc.OrganizationID, runID, string(from))
	default:
		res, err = db.Exec(ctx,
			`UPDATE mission_runs SET status = ?, version = version + 1, error_message = ?, updated_at = ?
			 WHERE organization_id = ? AND id = ? AND status = ?`,
			string(to), errMsg, formatUTC(ts), tc.OrganizationID, runID, string(from))
	}
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

type workItemRow struct {
	ID             string `db:"id"`
	OrganizationID string `db:"organization_id"`
	MissionRunID   string `db:"mission_run_id"`
	Title          string `db:"title"`
	Description    string `db:"description"`
	AgentID        string `db:"agent_id"`
	AgentVersionID string `db:"agent_version_id"`
	DependsOnJSON  string `db:"depends_on_json"`
	Status         string `db:"status"`
	Version        int64  `db:"version"`
	Priority       int64  `db:"priority"`
	CreatedAt      string `db:"created_at"`
	UpdatedAt      string `db:"updated_at"`
}

func (MissionRepository) ListWorkItemsByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]mission.WorkItem, error) {
	rows, err := db.Select[workItemRow](ctx,
		`SELECT id, organization_id, mission_run_id, title, description, agent_id, agent_version_id, depends_on_json, status, version, priority, created_at, updated_at
		 FROM work_items WHERE organization_id = ? AND mission_run_id = ? ORDER BY priority DESC, id ASC`, tc.OrganizationID, runID)
	if err != nil {
		return nil, err
	}
	out := make([]mission.WorkItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, mission.WorkItem{
			ID:             r.ID,
			OrganizationID: r.OrganizationID,
			MissionRunID:   r.MissionRunID,
			Title:          r.Title,
			Description:    r.Description,
			AgentID:        r.AgentID,
			AgentVersionID: r.AgentVersionID,
			DependsOnJSON:  r.DependsOnJSON,
			Status:         mission.WorkItemStatus(r.Status),
			Version:        int(r.Version),
			Priority:       int(r.Priority),
			CreatedAt:      parseUTC(r.CreatedAt),
			UpdatedAt:      parseUTC(r.UpdatedAt),
		})
	}
	return out, nil
}

func (MissionRepository) TransitionWorkItemStatus(ctx context.Context, tc tenancy.TenantContext, workItemID string, from, to mission.WorkItemStatus, updatedAt time.Time) error {
	if err := mission.ValidateWorkItemTransition(from, to); err != nil {
		return err
	}
	res, err := db.Exec(ctx,
		`UPDATE work_items SET status = ?, version = version + 1, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		string(to), formatUTC(updatedAt), tc.OrganizationID, workItemID, string(from))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

type executionRow struct {
	ID             string  `db:"id"`
	OrganizationID string  `db:"organization_id"`
	MissionRunID   string  `db:"mission_run_id"`
	WorkItemID     string  `db:"work_item_id"`
	AgentVersionID string  `db:"agent_version_id"`
	ModelProvider  string  `db:"model_provider"`
	ModelName      string  `db:"model_name"`
	Status         string  `db:"status"`
	Version        int64   `db:"version"`
	InputJSON      string  `db:"input_json"`
	OutputText     string  `db:"output_text"`
	ToolCallsJSON  string  `db:"tool_calls_json"`
	InputTokens    int64   `db:"input_tokens"`
	OutputTokens   int64   `db:"output_tokens"`
	CostMicroUSD   int64   `db:"cost_micro_usd"`
	ErrorMessage   string  `db:"error_message"`
	PayloadHash    string  `db:"payload_hash"`
	StartedAt      *string `db:"started_at"`
	FinishedAt     *string `db:"finished_at"`
	SealedAt       *string `db:"sealed_at"`
	CreatedAt      string  `db:"created_at"`
	UpdatedAt      string  `db:"updated_at"`
}

func (r executionRow) toDomain() mission.Execution {
	var started, finished, sealed *time.Time
	if r.StartedAt != nil && *r.StartedAt != "" {
		t := parseUTC(*r.StartedAt)
		started = &t
	}
	if r.FinishedAt != nil && *r.FinishedAt != "" {
		t := parseUTC(*r.FinishedAt)
		finished = &t
	}
	if r.SealedAt != nil && *r.SealedAt != "" {
		t := parseUTC(*r.SealedAt)
		sealed = &t
	}
	return mission.Execution{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		MissionRunID:   r.MissionRunID,
		WorkItemID:     r.WorkItemID,
		AgentVersionID: r.AgentVersionID,
		ModelProvider:  r.ModelProvider,
		ModelName:      r.ModelName,
		Status:         mission.ExecutionStatus(r.Status),
		Version:        int(r.Version),
		InputJSON:      r.InputJSON,
		OutputText:     r.OutputText,
		ToolCallsJSON:  r.ToolCallsJSON,
		InputTokens:    r.InputTokens,
		OutputTokens:   r.OutputTokens,
		CostMicroUSD:   r.CostMicroUSD,
		ErrorMessage:   r.ErrorMessage,
		PayloadHash:    r.PayloadHash,
		StartedAt:      started,
		FinishedAt:     finished,
		SealedAt:       sealed,
		CreatedAt:      parseUTC(r.CreatedAt),
		UpdatedAt:      parseUTC(r.UpdatedAt),
	}
}

func (MissionRepository) FindExecution(ctx context.Context, tc tenancy.TenantContext, executionID string) (mission.Execution, error) {
	row, err := db.SelectOne[executionRow](ctx,
		`SELECT id, organization_id, mission_run_id, work_item_id, agent_version_id, model_provider, model_name, status, version, input_json, output_text, tool_calls_json, input_tokens, output_tokens, cost_micro_usd, error_message, payload_hash, started_at, finished_at, sealed_at, created_at, updated_at
		 FROM executions WHERE organization_id = ? AND id = ?`, tc.OrganizationID, executionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.Execution{}, shared.ErrNotFound
		}
		return mission.Execution{}, err
	}
	return row.toDomain(), nil
}

func (MissionRepository) ListExecutionsByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]mission.Execution, error) {
	rows, err := db.Select[executionRow](ctx,
		`SELECT id, organization_id, mission_run_id, work_item_id, agent_version_id, model_provider, model_name, status, version, input_json, output_text, tool_calls_json, input_tokens, output_tokens, cost_micro_usd, error_message, payload_hash, started_at, finished_at, sealed_at, created_at, updated_at
		 FROM executions WHERE organization_id = ? AND mission_run_id = ? ORDER BY id ASC`, tc.OrganizationID, runID)
	if err != nil {
		return nil, err
	}
	out := make([]mission.Execution, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (MissionRepository) MarkExecutionRunning(ctx context.Context, tc tenancy.TenantContext, executionID, provider, modelName string, startedAt time.Time) error {
	if err := mission.ValidateExecutionTransition(mission.ExecutionLeased, mission.ExecutionRunning); err != nil {
		return err
	}
	res, err := db.Exec(ctx,
		`UPDATE executions SET status = ?, model_provider = ?, model_name = ?, started_at = ?, version = version + 1, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		string(mission.ExecutionRunning), provider, modelName, formatUTC(startedAt), formatUTC(startedAt), tc.OrganizationID, executionID, string(mission.ExecutionLeased))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

func (MissionRepository) SealExecution(ctx context.Context, tc tenancy.TenantContext, exe mission.Execution, from mission.ExecutionStatus) error {
	if err := mission.ValidateExecutionTransition(from, exe.Status); err != nil {
		return err
	}
	fin := formatUTC(exe.UpdatedAt)
	if exe.FinishedAt != nil {
		fin = formatUTC(*exe.FinishedAt)
	}
	sealed := fin
	if exe.SealedAt != nil {
		sealed = formatUTC(*exe.SealedAt)
	}
	res, err := db.Exec(ctx,
		`UPDATE executions
		 SET status = ?, model_provider = ?, model_name = ?, output_text = ?, tool_calls_json = ?,
		     input_tokens = ?, output_tokens = ?, cost_micro_usd = ?, error_message = ?, payload_hash = ?,
		     finished_at = ?, sealed_at = ?, version = version + 1, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		string(exe.Status), exe.ModelProvider, exe.ModelName, exe.OutputText, exe.ToolCallsJSON,
		exe.InputTokens, exe.OutputTokens, exe.CostMicroUSD, exe.ErrorMessage, exe.PayloadHash,
		fin, sealed, formatUTC(exe.UpdatedAt), tc.OrganizationID, exe.ID, string(from))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

// --- DocumentRepository ---

type DocumentRepository struct{}

var _ mission.DocumentRepository = DocumentRepository{}

type docRow struct {
	ID             string `db:"id"`
	OrganizationID string `db:"organization_id"`
	ProjectID      string `db:"project_id"`
	Title          string `db:"title"`
	Content        string `db:"content"`
	CreatedAt      string `db:"created_at"`
	UpdatedAt      string `db:"updated_at"`
}

func (DocumentRepository) Create(ctx context.Context, tc tenancy.TenantContext, doc mission.Document) error {
	if doc.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO documents (id, organization_id, project_id, title, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		doc.ID, tc.OrganizationID, doc.ProjectID, doc.Title, doc.Content, formatUTC(doc.CreatedAt), formatUTC(doc.UpdatedAt))
	if err != nil && db.FailureOf(err) == db.ForeignKeyViolation {
		return shared.ErrCrossTenantAccess
	}
	return err
}

func (DocumentRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, docID string) (mission.Document, error) {
	row, err := db.SelectOne[docRow](ctx,
		`SELECT id, organization_id, project_id, title, content, created_at, updated_at
		 FROM documents WHERE organization_id = ? AND id = ?`, tc.OrganizationID, docID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.Document{}, shared.ErrNotFound
		}
		return mission.Document{}, err
	}
	return mission.Document{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		ProjectID:      row.ProjectID,
		Title:          row.Title,
		Content:        row.Content,
		CreatedAt:      parseUTC(row.CreatedAt),
		UpdatedAt:      parseUTC(row.UpdatedAt),
	}, nil
}

func (DocumentRepository) Search(ctx context.Context, tc tenancy.TenantContext, projectID, query string, limit int) ([]mission.Document, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	pattern := "%" + strings.TrimSpace(query) + "%"
	rows, err := db.Select[docRow](ctx,
		`SELECT id, organization_id, project_id, title, content, created_at, updated_at
		 FROM documents
		 WHERE organization_id = ? AND project_id = ? AND (title LIKE ? OR content LIKE ?)
		 ORDER BY id DESC LIMIT ?`, tc.OrganizationID, projectID, pattern, pattern, limit)
	if err != nil {
		return nil, err
	}
	out := make([]mission.Document, 0, len(rows))
	for _, r := range rows {
		out = append(out, mission.Document{
			ID:             r.ID,
			OrganizationID: r.OrganizationID,
			ProjectID:      r.ProjectID,
			Title:          r.Title,
			Content:        r.Content,
			CreatedAt:      parseUTC(r.CreatedAt),
			UpdatedAt:      parseUTC(r.UpdatedAt),
		})
	}
	return out, nil
}

// --- ArtifactRepository ---

type ArtifactRepository struct{}

var _ mission.ArtifactRepository = ArtifactRepository{}

type artifactRow struct {
	ID             string `db:"id"`
	OrganizationID string `db:"organization_id"`
	ProjectID      string `db:"project_id"`
	MissionRunID   string `db:"mission_run_id"`
	ExecutionID    string `db:"execution_id"`
	Name           string `db:"name"`
	ArtifactType   string `db:"artifact_type"`
	MIMEType       string `db:"mime_type"`
	StoragePath    string `db:"storage_path"`
	ContentSHA256  string `db:"content_sha256"`
	SizeBytes      int64  `db:"size_bytes"`
	Version        int64  `db:"version"`
	Visibility     string `db:"visibility"`
	CreatedAt      string `db:"created_at"`
}

func (r artifactRow) toDomain() mission.Artifact {
	return mission.Artifact{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		ProjectID:      r.ProjectID,
		MissionRunID:   r.MissionRunID,
		ExecutionID:    r.ExecutionID,
		Name:           r.Name,
		ArtifactType:   r.ArtifactType,
		MIMEType:       r.MIMEType,
		StoragePath:    r.StoragePath,
		ContentSHA256:  r.ContentSHA256,
		SizeBytes:      r.SizeBytes,
		Version:        int(r.Version),
		Visibility:     r.Visibility,
		CreatedAt:      parseUTC(r.CreatedAt),
	}
}

func (ArtifactRepository) Create(ctx context.Context, tc tenancy.TenantContext, art mission.Artifact) error {
	if art.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO artifacts (id, organization_id, project_id, mission_run_id, execution_id, name, artifact_type, mime_type, storage_path, content_sha256, size_bytes, version, visibility, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		art.ID, tc.OrganizationID, art.ProjectID, art.MissionRunID, art.ExecutionID, art.Name, art.ArtifactType, art.MIMEType, art.StoragePath, art.ContentSHA256, art.SizeBytes, art.Version, art.Visibility, formatUTC(art.CreatedAt))
	return err
}

func (ArtifactRepository) ListByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]mission.Artifact, error) {
	rows, err := db.Select[artifactRow](ctx,
		`SELECT id, organization_id, project_id, mission_run_id, execution_id, name, artifact_type, mime_type, storage_path, content_sha256, size_bytes, version, visibility, created_at
		 FROM artifacts WHERE organization_id = ? AND mission_run_id = ? ORDER BY id ASC`, tc.OrganizationID, runID)
	if err != nil {
		return nil, err
	}
	out := make([]mission.Artifact, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (ArtifactRepository) ListByOrg(ctx context.Context, tc tenancy.TenantContext, limit int) ([]mission.Artifact, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := db.Select[artifactRow](ctx,
		`SELECT id, organization_id, project_id, mission_run_id, execution_id, name, artifact_type, mime_type, storage_path, content_sha256, size_bytes, version, visibility, created_at
		 FROM artifacts WHERE organization_id = ? ORDER BY id DESC LIMIT ?`, tc.OrganizationID, limit)
	if err != nil {
		return nil, err
	}
	out := make([]mission.Artifact, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (ArtifactRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, artifactID string) (mission.Artifact, error) {
	row, err := db.SelectOne[artifactRow](ctx,
		`SELECT id, organization_id, project_id, mission_run_id, execution_id, name, artifact_type, mime_type, storage_path, content_sha256, size_bytes, version, visibility, created_at
		 FROM artifacts WHERE organization_id = ? AND id = ?`, tc.OrganizationID, artifactID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.Artifact{}, shared.ErrNotFound
		}
		return mission.Artifact{}, err
	}
	return row.toDomain(), nil
}
