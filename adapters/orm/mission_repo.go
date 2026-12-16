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
		`INSERT INTO missions (id, organization_id, project_id, team_id, default_agent_id, workflow_template_id, title, goal, status, version, created_by_user_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, tc.OrganizationID, m.ProjectID, m.TeamID, m.DefaultAgentID, m.WorkflowTemplateID, m.Title, m.Goal, string(m.Status), m.Version, m.CreatedByUserID, m.CreatedAt.UTC(), m.UpdatedAt.UTC()); err != nil {
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.ErrCrossTenantAccess
		}
		return err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO mission_runs (id, organization_id, mission_id, status, version, agent_version_id, team_version_id, workflow_version_id, model_provider_id, error_message, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, tc.OrganizationID, run.MissionID, string(run.Status), run.Version, run.AgentVersionID, run.TeamVersionID, run.WorkflowVersionID, run.ModelProviderID, run.ErrorMessage, run.CreatedAt.UTC(), run.UpdatedAt.UTC()); err != nil {
		return err
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO work_items (id, organization_id, mission_run_id, node_key, stage_name, stage_role, title, description, agent_id, agent_version_id, depends_on_json, parent_node_key, team_version_id, pause_after, round, supersedes_work_item_id, status, version, priority, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		wi.ID, tc.OrganizationID, wi.MissionRunID, wi.NodeKey, wi.StageName, wi.StageRole, wi.Title, wi.Description, wi.AgentID, wi.AgentVersionID, wi.DependsOnJSON, wi.ParentNodeKey, wi.TeamVersionID, boolInt(wi.PauseAfter), roundOrOne(wi.Round), wi.SupersedesWorkItemID, string(wi.Status), wi.Version, wi.Priority, wi.CreatedAt.UTC(), wi.UpdatedAt.UTC()); err != nil {
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO executions (id, organization_id, mission_run_id, work_item_id, agent_version_id, model_provider, model_name, status, version, input_json, output_text, tool_calls_json, input_tokens, output_tokens, cost_micro_usd, error_message, payload_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		exe.ID, tc.OrganizationID, exe.MissionRunID, exe.WorkItemID, exe.AgentVersionID, exe.ModelProvider, exe.ModelName, string(exe.Status), exe.Version, exe.InputJSON, exe.OutputText, exe.ToolCallsJSON, exe.InputTokens, exe.OutputTokens, exe.CostMicroUSD, exe.ErrorMessage, exe.PayloadHash, exe.CreatedAt.UTC(), exe.UpdatedAt.UTC())
	return err
}

func (MissionRepository) CreateMission(ctx context.Context, tc tenancy.TenantContext, m mission.Mission) error {
	if m.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO missions (id, organization_id, project_id, team_id, default_agent_id, workflow_template_id, title, goal, status, version, created_by_user_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, tc.OrganizationID, m.ProjectID, m.TeamID, m.DefaultAgentID, m.WorkflowTemplateID, m.Title, m.Goal, string(m.Status), m.Version, m.CreatedByUserID, m.CreatedAt.UTC(), m.UpdatedAt.UTC())
	if err != nil {
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.ErrCrossTenantAccess
		}
		return err
	}
	return nil
}

func (MissionRepository) CreateRun(ctx context.Context, tc tenancy.TenantContext, run mission.MissionRun) error {
	if run.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO mission_runs (id, organization_id, mission_id, status, version, agent_version_id, team_version_id, workflow_version_id, model_provider_id, error_message, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, tc.OrganizationID, run.MissionID, string(run.Status), run.Version, run.AgentVersionID, run.TeamVersionID, run.WorkflowVersionID, run.ModelProviderID, run.ErrorMessage, run.CreatedAt.UTC(), run.UpdatedAt.UTC())
	return err
}

func (MissionRepository) CreateTeamMissionAndRun(ctx context.Context, tc tenancy.TenantContext, m mission.Mission, run mission.MissionRun) error {
	if m.OrganizationID != tc.OrganizationID || run.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	if err := (MissionRepository{}).CreateMission(ctx, tc, m); err != nil {
		return err
	}
	return (MissionRepository{}).CreateRun(ctx, tc, run)
}

func (MissionRepository) CreateWorkItems(ctx context.Context, tc tenancy.TenantContext, items []mission.WorkItem) error {
	for _, wi := range items {
		if wi.OrganizationID != tc.OrganizationID {
			return shared.ErrCrossTenantAccess
		}
		if _, err := db.Exec(ctx,
			`INSERT INTO work_items (id, organization_id, mission_run_id, node_key, stage_name, stage_role, title, description, agent_id, agent_version_id, depends_on_json, parent_node_key, team_version_id, pause_after, round, supersedes_work_item_id, status, version, priority, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			wi.ID, tc.OrganizationID, wi.MissionRunID, wi.NodeKey, wi.StageName, wi.StageRole, wi.Title, wi.Description, wi.AgentID, wi.AgentVersionID, wi.DependsOnJSON, wi.ParentNodeKey, wi.TeamVersionID, boolInt(wi.PauseAfter), roundOrOne(wi.Round), wi.SupersedesWorkItemID, string(wi.Status), wi.Version, wi.Priority, wi.CreatedAt.UTC(), wi.UpdatedAt.UTC()); err != nil {
			return err
		}
	}
	return nil
}

func (MissionRepository) CreateExecution(ctx context.Context, tc tenancy.TenantContext, exe mission.Execution) error {
	if exe.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO executions (id, organization_id, mission_run_id, work_item_id, agent_version_id, model_provider, model_name, status, version, input_json, output_text, tool_calls_json, input_tokens, output_tokens, cost_micro_usd, error_message, payload_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		exe.ID, tc.OrganizationID, exe.MissionRunID, exe.WorkItemID, exe.AgentVersionID, exe.ModelProvider, exe.ModelName, string(exe.Status), exe.Version, exe.InputJSON, exe.OutputText, exe.ToolCallsJSON, exe.InputTokens, exe.OutputTokens, exe.CostMicroUSD, exe.ErrorMessage, exe.PayloadHash, exe.CreatedAt.UTC(), exe.UpdatedAt.UTC())
	return err
}

type missionRow struct {
	ID                 string    `db:"id"`
	OrganizationID     string    `db:"organization_id"`
	ProjectID          string    `db:"project_id"`
	TeamID             *string   `db:"team_id"`
	DefaultAgentID     *string   `db:"default_agent_id"`
	WorkflowTemplateID string    `db:"workflow_template_id"`
	Title              string    `db:"title"`
	Goal               string    `db:"goal"`
	Status             string    `db:"status"`
	Version            int64     `db:"version"`
	CreatedByUserID    string    `db:"created_by_user_id"`
	CreatedAt          time.Time `db:"created_at"`
	UpdatedAt          time.Time `db:"updated_at"`
}

func (r missionRow) toDomain() mission.Mission {
	return mission.Mission{
		ID:                 r.ID,
		OrganizationID:     r.OrganizationID,
		ProjectID:          r.ProjectID,
		TeamID:             r.TeamID,
		DefaultAgentID:     r.DefaultAgentID,
		WorkflowTemplateID: r.WorkflowTemplateID,
		Title:              r.Title,
		Goal:               r.Goal,
		Status:             mission.MissionStatus(r.Status),
		Version:            int(r.Version),
		CreatedByUserID:    r.CreatedByUserID,
		CreatedAt:          r.CreatedAt.UTC(),
		UpdatedAt:          r.UpdatedAt.UTC(),
	}
}

func (MissionRepository) FindMission(ctx context.Context, tc tenancy.TenantContext, missionID string) (mission.Mission, error) {
	row, err := db.SelectOne[missionRow](ctx,
		`SELECT id, organization_id, project_id, team_id, default_agent_id, workflow_template_id, title, goal, status, version, created_by_user_id, created_at, updated_at
		 FROM missions WHERE organization_id = ? AND id = ?`, tc.OrganizationID, missionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.Mission{}, shared.ErrNotFound
		}
		return mission.Mission{}, err
	}
	return row.toDomain(), nil
}

// UpdateProject reassigns a mission to another project (V1.6 backfill, DOMAIN-MODEL §4.1a).
func (MissionRepository) UpdateProject(ctx context.Context, tc tenancy.TenantContext, missionID, projectID string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE missions SET project_id = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ?`,
		projectID, updatedAt.UTC(), tc.OrganizationID, missionID)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (MissionRepository) ListMissions(ctx context.Context, tc tenancy.TenantContext, limit int) ([]mission.Mission, error) {
	items, _, err := (MissionRepository{}).ListMissionsPage(ctx, tc, mission.ListMissionsFilter{Limit: limit})
	return items, err
}

func (MissionRepository) ListMissionsPage(ctx context.Context, tc tenancy.TenantContext, f mission.ListMissionsFilter) ([]mission.Mission, int, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	q := strings.TrimSpace(f.Query)
	status := strings.TrimSpace(f.Status)

	where := `organization_id = ?`
	args := []any{tc.OrganizationID}
	if p := strings.TrimSpace(f.ProjectID); p != "" {
		where += ` AND project_id = ?`
		args = append(args, p)
	}
	if status != "" {
		where += ` AND status = ?`
		args = append(args, status)
	}
	if q != "" {
		where += ` AND (title LIKE ? OR goal LIKE ?)`
		pat := "%" + q + "%"
		args = append(args, pat, pat)
	}

	total, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM missions WHERE `+where, args...)
	if err != nil {
		return nil, 0, err
	}

	listArgs := append(append([]any{}, args...), limit, offset)
	rows, err := db.Select[missionRow](ctx,
		`SELECT id, organization_id, project_id, team_id, default_agent_id, workflow_template_id, title, goal, status, version, created_by_user_id, created_at, updated_at
		 FROM missions WHERE `+where+` ORDER BY id DESC LIMIT ? OFFSET ?`, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	out := make([]mission.Mission, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, int(total), nil
}

func (MissionRepository) TransitionMissionStatus(ctx context.Context, tc tenancy.TenantContext, missionID string, from, to mission.MissionStatus, updatedAt time.Time) error {
	if err := mission.ValidateMissionTransition(from, to); err != nil {
		return err
	}
	res, err := db.Exec(ctx,
		`UPDATE missions SET status = ?, version = version + 1, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		string(to), updatedAt.UTC(), tc.OrganizationID, missionID, string(from))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

type runRow struct {
	ID                string     `db:"id"`
	OrganizationID    string     `db:"organization_id"`
	MissionID         string     `db:"mission_id"`
	Status            string     `db:"status"`
	Version           int64      `db:"version"`
	AgentVersionID    string     `db:"agent_version_id"`
	TeamVersionID     string     `db:"team_version_id"`
	WorkflowVersionID string     `db:"workflow_version_id"`
	ModelProviderID   *string    `db:"model_provider_id"`
	StartedAt         *time.Time `db:"started_at"`
	FinishedAt        *time.Time `db:"finished_at"`
	ErrorMessage      string     `db:"error_message"`
	CreatedAt         time.Time  `db:"created_at"`
	UpdatedAt         time.Time  `db:"updated_at"`
}

func (r runRow) toDomain() mission.MissionRun {
	return mission.MissionRun{
		ID:                r.ID,
		OrganizationID:    r.OrganizationID,
		MissionID:         r.MissionID,
		Status:            mission.RunStatus(r.Status),
		Version:           int(r.Version),
		AgentVersionID:    r.AgentVersionID,
		TeamVersionID:     r.TeamVersionID,
		WorkflowVersionID: r.WorkflowVersionID,
		ModelProviderID:   r.ModelProviderID,
		StartedAt:         r.StartedAt,
		FinishedAt:        r.FinishedAt,
		ErrorMessage:      r.ErrorMessage,
		CreatedAt:         r.CreatedAt.UTC(),
		UpdatedAt:         r.UpdatedAt.UTC(),
	}
}

func (MissionRepository) FindRun(ctx context.Context, tc tenancy.TenantContext, runID string) (mission.MissionRun, error) {
	row, err := db.SelectOne[runRow](ctx,
		`SELECT id, organization_id, mission_id, status, version, agent_version_id, team_version_id, workflow_version_id, model_provider_id, started_at, finished_at, error_message, created_at, updated_at
		 FROM mission_runs WHERE organization_id = ? AND id = ?`, tc.OrganizationID, runID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.MissionRun{}, shared.ErrNotFound
		}
		return mission.MissionRun{}, err
	}
	return row.toDomain(), nil
}

func (MissionRepository) FindLatestRunByMission(ctx context.Context, tc tenancy.TenantContext, missionID string) (mission.MissionRun, error) {
	row, err := db.SelectOne[runRow](ctx,
		`SELECT id, organization_id, mission_id, status, version, agent_version_id, team_version_id, workflow_version_id, model_provider_id, started_at, finished_at, error_message, created_at, updated_at
		 FROM mission_runs WHERE organization_id = ? AND mission_id = ? ORDER BY id DESC LIMIT 1`,
		tc.OrganizationID, missionID)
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
	utc := ts.UTC()
	switch to {
	case mission.RunRunning, mission.RunPlanning:
		res, err = db.Exec(ctx,
			`UPDATE mission_runs SET status = ?, version = version + 1, started_at = COALESCE(started_at, ?), updated_at = ?
			 WHERE organization_id = ? AND id = ? AND status = ?`,
			string(to), utc, utc, tc.OrganizationID, runID, string(from))
	case mission.RunCompleted, mission.RunFailed, mission.RunCancelled:
		res, err = db.Exec(ctx,
			`UPDATE mission_runs SET status = ?, version = version + 1, error_message = ?, finished_at = ?, updated_at = ?
			 WHERE organization_id = ? AND id = ? AND status = ?`,
			string(to), errMsg, utc, utc, tc.OrganizationID, runID, string(from))
	default:
		res, err = db.Exec(ctx,
			`UPDATE mission_runs SET status = ?, version = version + 1, error_message = ?, updated_at = ?
			 WHERE organization_id = ? AND id = ? AND status = ?`,
			string(to), errMsg, utc, tc.OrganizationID, runID, string(from))
	}
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

type workItemRow struct {
	ID                   string    `db:"id"`
	OrganizationID       string    `db:"organization_id"`
	MissionRunID         string    `db:"mission_run_id"`
	NodeKey              string    `db:"node_key"`
	StageName            string    `db:"stage_name"`
	StageRole            string    `db:"stage_role"`
	Title                string    `db:"title"`
	Description          string    `db:"description"`
	AgentID              string    `db:"agent_id"`
	AgentVersionID       string    `db:"agent_version_id"`
	DependsOnJSON        string    `db:"depends_on_json"`
	ParentNodeKey        string    `db:"parent_node_key"`
	TeamVersionID        string    `db:"team_version_id"`
	PauseAfter           int64     `db:"pause_after"`
	Round                int64     `db:"round"`
	SupersedesWorkItemID string    `db:"supersedes_work_item_id"`
	Status               string    `db:"status"`
	Version              int64     `db:"version"`
	Priority             int64     `db:"priority"`
	CreatedAt            time.Time `db:"created_at"`
	UpdatedAt            time.Time `db:"updated_at"`
}

func (r workItemRow) toDomain() mission.WorkItem {
	return mission.WorkItem{
		ID:                   r.ID,
		OrganizationID:       r.OrganizationID,
		MissionRunID:         r.MissionRunID,
		NodeKey:              r.NodeKey,
		StageName:            r.StageName,
		StageRole:            r.StageRole,
		Title:                r.Title,
		Description:          r.Description,
		AgentID:              r.AgentID,
		AgentVersionID:       r.AgentVersionID,
		DependsOnJSON:        r.DependsOnJSON,
		ParentNodeKey:        r.ParentNodeKey,
		TeamVersionID:        r.TeamVersionID,
		PauseAfter:           r.PauseAfter != 0,
		Round:                int(r.Round),
		SupersedesWorkItemID: r.SupersedesWorkItemID,
		Status:               mission.WorkItemStatus(r.Status),
		Version:              int(r.Version),
		Priority:             int(r.Priority),
		CreatedAt:            r.CreatedAt.UTC(),
		UpdatedAt:            r.UpdatedAt.UTC(),
	}
}

func (MissionRepository) FindWorkItem(ctx context.Context, tc tenancy.TenantContext, workItemID string) (mission.WorkItem, error) {
	row, err := db.SelectOne[workItemRow](ctx,
		`SELECT id, organization_id, mission_run_id, node_key, stage_name, stage_role, title, description, agent_id, agent_version_id, depends_on_json, parent_node_key, team_version_id, pause_after, round, supersedes_work_item_id, status, version, priority, created_at, updated_at
		 FROM work_items WHERE organization_id = ? AND id = ?`, tc.OrganizationID, workItemID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.WorkItem{}, shared.ErrNotFound
		}
		return mission.WorkItem{}, err
	}
	return row.toDomain(), nil
}

func (MissionRepository) ListWorkItemsByRun(ctx context.Context, tc tenancy.TenantContext, runID string) ([]mission.WorkItem, error) {
	rows, err := db.Select[workItemRow](ctx,
		`SELECT id, organization_id, mission_run_id, node_key, stage_name, stage_role, title, description, agent_id, agent_version_id, depends_on_json, parent_node_key, team_version_id, pause_after, round, supersedes_work_item_id, status, version, priority, created_at, updated_at
		 FROM work_items WHERE organization_id = ? AND mission_run_id = ? ORDER BY priority DESC, id ASC`, tc.OrganizationID, runID)
	if err != nil {
		return nil, err
	}
	out := make([]mission.WorkItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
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
		string(to), updatedAt.UTC(), tc.OrganizationID, workItemID, string(from))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

func (MissionRepository) UpdateWorkItemDepends(ctx context.Context, tc tenancy.TenantContext, workItemID, dependsJSON string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE work_items SET depends_on_json = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		dependsJSON, updatedAt.UTC(), tc.OrganizationID, workItemID, string(mission.WorkItemPending))
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrStateConflict
	}
	return nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func roundOrOne(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

func (MissionRepository) UpsertRunControl(ctx context.Context, tc tenancy.TenantContext, ctrl mission.RunControl) error {
	if ctrl.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO run_controls (mission_run_id, organization_id, durable_workflow_id, pause_work_item_id, pause_token, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT (mission_run_id) DO UPDATE SET
		   durable_workflow_id = CASE WHEN excluded.durable_workflow_id <> '' THEN excluded.durable_workflow_id ELSE run_controls.durable_workflow_id END,
		   pause_work_item_id = excluded.pause_work_item_id,
		   pause_token = excluded.pause_token,
		   updated_at = excluded.updated_at`,
		ctrl.MissionRunID, tc.OrganizationID, ctrl.DurableWorkflowID, ctrl.PauseWorkItemID, ctrl.PauseToken, ctrl.UpdatedAt.UTC())
	return err
}

type runControlRow struct {
	MissionRunID      string    `db:"mission_run_id"`
	OrganizationID    string    `db:"organization_id"`
	DurableWorkflowID string    `db:"durable_workflow_id"`
	PauseWorkItemID   string    `db:"pause_work_item_id"`
	PauseToken        string    `db:"pause_token"`
	UpdatedAt         time.Time `db:"updated_at"`
}

func (MissionRepository) FindRunControl(ctx context.Context, tc tenancy.TenantContext, runID string) (mission.RunControl, bool, error) {
	row, err := db.SelectOne[runControlRow](ctx,
		`SELECT mission_run_id, organization_id, durable_workflow_id, pause_work_item_id, pause_token, updated_at
		 FROM run_controls WHERE organization_id = ? AND mission_run_id = ?`, tc.OrganizationID, runID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.RunControl{}, false, nil
		}
		return mission.RunControl{}, false, err
	}
	return mission.RunControl{
		MissionRunID:      row.MissionRunID,
		OrganizationID:    row.OrganizationID,
		DurableWorkflowID: row.DurableWorkflowID,
		PauseWorkItemID:   row.PauseWorkItemID,
		PauseToken:        row.PauseToken,
		UpdatedAt:         row.UpdatedAt.UTC(),
	}, true, nil
}

func (MissionRepository) InsertRunRevision(ctx context.Context, tc tenancy.TenantContext, rev mission.RunRevision) error {
	if rev.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO run_revisions (id, organization_id, mission_run_id, round, kind, target_work_item_id, note, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rev.ID, tc.OrganizationID, rev.MissionRunID, rev.Round, rev.Kind, rev.TargetWorkItemID, rev.Note, rev.CreatedAt.UTC())
	return err
}

func (MissionRepository) CountRunRevisions(ctx context.Context, tc tenancy.TenantContext, runID, kind string) (int, error) {
	n, err := db.SelectOne[int64](ctx,
		`SELECT COUNT(*) FROM run_revisions WHERE organization_id = ? AND mission_run_id = ? AND kind = ?`,
		tc.OrganizationID, runID, kind)
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

type executionRow struct {
	ID             string     `db:"id"`
	OrganizationID string     `db:"organization_id"`
	MissionRunID   string     `db:"mission_run_id"`
	WorkItemID     string     `db:"work_item_id"`
	AgentVersionID string     `db:"agent_version_id"`
	ModelProvider  string     `db:"model_provider"`
	ModelName      string     `db:"model_name"`
	Status         string     `db:"status"`
	Version        int64      `db:"version"`
	InputJSON      string     `db:"input_json"`
	OutputText     string     `db:"output_text"`
	ToolCallsJSON  string     `db:"tool_calls_json"`
	InputTokens    int64      `db:"input_tokens"`
	OutputTokens   int64      `db:"output_tokens"`
	CostMicroUSD   int64      `db:"cost_micro_usd"`
	ErrorMessage   string     `db:"error_message"`
	PayloadHash    string     `db:"payload_hash"`
	StartedAt      *time.Time `db:"started_at"`
	FinishedAt     *time.Time `db:"finished_at"`
	SealedAt       *time.Time `db:"sealed_at"`
	CreatedAt      time.Time  `db:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at"`
}

func (r executionRow) toDomain() mission.Execution {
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
		StartedAt:      r.StartedAt,
		FinishedAt:     r.FinishedAt,
		SealedAt:       r.SealedAt,
		CreatedAt:      r.CreatedAt.UTC(),
		UpdatedAt:      r.UpdatedAt.UTC(),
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
	utc := startedAt.UTC()
	res, err := db.Exec(ctx,
		`UPDATE executions SET status = ?, model_provider = ?, model_name = ?, started_at = ?, version = version + 1, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		string(mission.ExecutionRunning), provider, modelName, utc, utc, tc.OrganizationID, executionID, string(mission.ExecutionLeased))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

func (MissionRepository) SealExecution(ctx context.Context, tc tenancy.TenantContext, exe mission.Execution, from mission.ExecutionStatus) error {
	if err := mission.ValidateExecutionTransition(from, exe.Status); err != nil {
		return err
	}
	fin := exe.UpdatedAt.UTC()
	if exe.FinishedAt != nil {
		fin = exe.FinishedAt.UTC()
	}
	sealed := fin
	if exe.SealedAt != nil {
		sealed = exe.SealedAt.UTC()
	}
	res, err := db.Exec(ctx,
		`UPDATE executions
		 SET status = ?, model_provider = ?, model_name = ?, output_text = ?, tool_calls_json = ?,
		     input_tokens = ?, output_tokens = ?, cost_micro_usd = ?, error_message = ?, payload_hash = ?,
		     finished_at = ?, sealed_at = ?, version = version + 1, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND status = ?`,
		string(exe.Status), exe.ModelProvider, exe.ModelName, exe.OutputText, exe.ToolCallsJSON,
		exe.InputTokens, exe.OutputTokens, exe.CostMicroUSD, exe.ErrorMessage, exe.PayloadHash,
		fin, sealed, exe.UpdatedAt.UTC(), tc.OrganizationID, exe.ID, string(from))
	if err != nil {
		return err
	}
	return AssertCAS(res)
}

// --- DocumentRepository ---

type DocumentRepository struct{}

var _ mission.DocumentRepository = DocumentRepository{}

type docRow struct {
	ID             string     `db:"id"`
	OrganizationID string     `db:"organization_id"`
	ProjectID      string     `db:"project_id"`
	Title          string     `db:"title"`
	Content        string     `db:"content"`
	ArchivedAt     *time.Time `db:"archived_at"`
	CreatedAt      time.Time  `db:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at"`
}

func (DocumentRepository) Create(ctx context.Context, tc tenancy.TenantContext, doc mission.Document) error {
	if doc.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO documents (id, organization_id, project_id, title, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		doc.ID, tc.OrganizationID, doc.ProjectID, doc.Title, doc.Content, doc.CreatedAt.UTC(), doc.UpdatedAt.UTC())
	if err != nil && db.FailureOf(err) == db.ForeignKeyViolation {
		return shared.ErrCrossTenantAccess
	}
	return err
}

func (DocumentRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, docID string) (mission.Document, error) {
	row, err := db.SelectOne[docRow](ctx,
		`SELECT id, organization_id, project_id, title, content, archived_at, created_at, updated_at
		 FROM documents WHERE organization_id = ? AND id = ? AND archived_at IS NULL`, tc.OrganizationID, docID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.Document{}, shared.ErrNotFound
		}
		return mission.Document{}, err
	}
	return docRowToDomain(row), nil
}

func docRowToDomain(row docRow) mission.Document {
	var archivedAt *time.Time
	if row.ArchivedAt != nil {
		v := row.ArchivedAt.UTC()
		archivedAt = &v
	}
	return mission.Document{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		ProjectID:      row.ProjectID,
		Title:          row.Title,
		Content:        row.Content,
		ArchivedAt:     archivedAt,
		CreatedAt:      row.CreatedAt.UTC(),
		UpdatedAt:      row.UpdatedAt.UTC(),
	}
}

func (DocumentRepository) Search(ctx context.Context, tc tenancy.TenantContext, projectID, query string, includeArchived bool, limit int) ([]mission.Document, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	pattern := "%" + strings.TrimSpace(query) + "%"
	archivedCond := "archived_at IS NULL"
	if includeArchived {
		archivedCond = "1 = 1"
	}
	rows, err := db.Select[docRow](ctx,
		`SELECT id, organization_id, project_id, title, content, archived_at, created_at, updated_at
		 FROM documents
		 WHERE organization_id = ? AND project_id = ? AND `+archivedCond+` AND (title LIKE ? OR content LIKE ?)
		 ORDER BY id DESC LIMIT ?`, tc.OrganizationID, projectID, pattern, pattern, limit)
	if err != nil {
		return nil, err
	}
	out := make([]mission.Document, 0, len(rows))
	for _, r := range rows {
		out = append(out, docRowToDomain(r))
	}
	return out, nil
}

func (DocumentRepository) Update(ctx context.Context, tc tenancy.TenantContext, docID, title, content string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE documents SET title = ?, content = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND archived_at IS NULL`,
		title, content, updatedAt.UTC(), tc.OrganizationID, docID)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

// Archive soft-deletes a document: it disappears from lists/search and cannot be used as new
// context, while document_versions remain readable (DOMAIN-MODEL §6.1b).
func (DocumentRepository) Archive(ctx context.Context, tc tenancy.TenantContext, docID string, archivedAt time.Time) error {
	at := archivedAt.UTC()
	res, err := db.Exec(ctx,
		`UPDATE documents SET archived_at = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ? AND archived_at IS NULL`,
		at, at, tc.OrganizationID, docID)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (DocumentRepository) NextVersionNumber(ctx context.Context, tc tenancy.TenantContext, docID string) (int, error) {
	n, err := db.SelectOne[int64](ctx,
		`SELECT COALESCE(MAX(version_number), 0) FROM document_versions
		 WHERE organization_id = ? AND document_id = ?`, tc.OrganizationID, docID)
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func (DocumentRepository) AppendVersion(ctx context.Context, tc tenancy.TenantContext, v mission.DocumentVersion) error {
	if v.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO document_versions (
			id, organization_id, document_id, project_id, version_number, title, content, content_sha256, created_by_user_id, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, tc.OrganizationID, v.DocumentID, v.ProjectID, v.VersionNumber, v.Title, v.Content, v.ContentSHA256, v.CreatedByUserID, v.CreatedAt.UTC())
	if err != nil && db.FailureOf(err) == db.ForeignKeyViolation {
		return shared.ErrCrossTenantAccess
	}
	return err
}

type docVersionRow struct {
	ID              string    `db:"id"`
	OrganizationID  string    `db:"organization_id"`
	DocumentID      string    `db:"document_id"`
	ProjectID       string    `db:"project_id"`
	VersionNumber   int64     `db:"version_number"`
	Title           string    `db:"title"`
	Content         string    `db:"content"`
	ContentSHA256   string    `db:"content_sha256"`
	CreatedByUserID string    `db:"created_by_user_id"`
	CreatedAt       time.Time `db:"created_at"`
}

func (r docVersionRow) toDomain() mission.DocumentVersion {
	return mission.DocumentVersion{
		ID:              r.ID,
		OrganizationID:  r.OrganizationID,
		DocumentID:      r.DocumentID,
		ProjectID:       r.ProjectID,
		VersionNumber:   int(r.VersionNumber),
		Title:           r.Title,
		Content:         r.Content,
		ContentSHA256:   r.ContentSHA256,
		CreatedByUserID: r.CreatedByUserID,
		CreatedAt:       r.CreatedAt.UTC(),
	}
}

func (DocumentRepository) ListVersions(ctx context.Context, tc tenancy.TenantContext, docID string) ([]mission.DocumentVersion, error) {
	rows, err := db.Select[docVersionRow](ctx,
		`SELECT id, organization_id, document_id, project_id, version_number, title, content, content_sha256, created_by_user_id, created_at
		 FROM document_versions WHERE organization_id = ? AND document_id = ?
		 ORDER BY version_number DESC`, tc.OrganizationID, docID)
	if err != nil {
		return nil, err
	}
	out := make([]mission.DocumentVersion, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.toDomain())
	}
	return out, nil
}

func (DocumentRepository) FindVersion(ctx context.Context, tc tenancy.TenantContext, docID string, versionNumber int) (mission.DocumentVersion, error) {
	row, err := db.SelectOne[docVersionRow](ctx,
		`SELECT id, organization_id, document_id, project_id, version_number, title, content, content_sha256, created_by_user_id, created_at
		 FROM document_versions WHERE organization_id = ? AND document_id = ? AND version_number = ?`,
		tc.OrganizationID, docID, versionNumber)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return mission.DocumentVersion{}, shared.ErrNotFound
		}
		return mission.DocumentVersion{}, err
	}
	return row.toDomain(), nil
}

// --- ArtifactRepository ---

type ArtifactRepository struct{}

var _ mission.ArtifactRepository = ArtifactRepository{}

// UpdateProjectByMission follows a mission reassignment so deliverables stay filed
// under the same project (evidence hashes never include project_id).
func (ArtifactRepository) UpdateProjectByMission(ctx context.Context, tc tenancy.TenantContext, missionID, projectID string) error {
	_, err := db.Exec(ctx,
		`UPDATE artifacts SET project_id = ?
		 WHERE organization_id = ? AND mission_run_id IN (
			SELECT id FROM mission_runs WHERE organization_id = ? AND mission_id = ?
		 )`,
		projectID, tc.OrganizationID, tc.OrganizationID, missionID)
	return err
}

type artifactRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	ProjectID      string    `db:"project_id"`
	MissionRunID   string    `db:"mission_run_id"`
	ExecutionID    string    `db:"execution_id"`
	Name           string    `db:"name"`
	ArtifactType   string    `db:"artifact_type"`
	MIMEType       string    `db:"mime_type"`
	StoragePath    string    `db:"storage_path"`
	ContentSHA256  string    `db:"content_sha256"`
	SizeBytes      int64     `db:"size_bytes"`
	Version        int64     `db:"version"`
	Visibility     string    `db:"visibility"`
	CreatedAt      time.Time `db:"created_at"`
	MissionTitle   string    `db:"mission_title"`
	ProjectName    string    `db:"project_name"`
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
		CreatedAt:      r.CreatedAt.UTC(),
		MissionTitle:   r.MissionTitle,
		ProjectName:    r.ProjectName,
	}
}

func (ArtifactRepository) Create(ctx context.Context, tc tenancy.TenantContext, art mission.Artifact) error {
	if art.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO artifacts (id, organization_id, project_id, mission_run_id, execution_id, name, artifact_type, mime_type, storage_path, content_sha256, size_bytes, version, visibility, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		art.ID, tc.OrganizationID, art.ProjectID, art.MissionRunID, art.ExecutionID, art.Name, art.ArtifactType, art.MIMEType, art.StoragePath, art.ContentSHA256, art.SizeBytes, art.Version, art.Visibility, art.CreatedAt.UTC())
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

func (ArtifactRepository) ListByOrg(ctx context.Context, tc tenancy.TenantContext, projectID, query string, limit int) ([]mission.Artifact, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	where := `a.organization_id = ?`
	args := []any{tc.OrganizationID}
	if p := strings.TrimSpace(projectID); p != "" {
		where += ` AND a.project_id = ?`
		args = append(args, p)
	}
	if q := strings.TrimSpace(query); q != "" {
		pattern := "%" + q + "%"
		where += ` AND (a.name LIKE ? OR m.title LIKE ?)`
		args = append(args, pattern, pattern)
	}
	args = append(args, limit)
	rows, err := db.Select[artifactRow](ctx,
		`SELECT a.id, a.organization_id, a.project_id, a.mission_run_id, a.execution_id, a.name, a.artifact_type, a.mime_type, a.storage_path, a.content_sha256, a.size_bytes, a.version, a.visibility, a.created_at,
		 COALESCE(m.title, '') AS mission_title, COALESCE(p.name, '') AS project_name
		 FROM artifacts a
		 LEFT JOIN mission_runs r ON r.organization_id = a.organization_id AND r.id = a.mission_run_id
		 LEFT JOIN missions m ON m.organization_id = a.organization_id AND m.id = r.mission_id
		 LEFT JOIN projects p ON p.organization_id = a.organization_id AND p.id = a.project_id
		 WHERE `+where+` ORDER BY a.id DESC LIMIT ?`, args...)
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
