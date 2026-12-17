package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"

	"mosaic/domain/shared"
	"mosaic/domain/team"
	"mosaic/domain/tenancy"
	"mosaic/domain/workflow"
)

// --- TeamRepository ---

type TeamRepository struct{}

var _ team.TeamRepository = TeamRepository{}

type teamRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	WorkspaceID    string    `db:"workspace_id"`
	Name           string    `db:"name"`
	Description    string    `db:"description"`
	MembersJSON    string    `db:"members_json"`
	LeadAgentID    string    `db:"lead_agent_id"`
	SeedKey        *string   `db:"seed_key"`
	Status         string    `db:"status"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

const teamCols = `t.id, t.organization_id, t.workspace_id, t.name, t.description, t.members_json, t.lead_agent_id, t.seed_key, t.status, t.created_at, t.updated_at`

func (r teamRow) toDomain() team.Team {
	seedKey := ""
	if r.SeedKey != nil {
		seedKey = *r.SeedKey
	}
	status := r.Status
	if status == "" {
		status = team.StatusActive
	}
	return team.Team{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		WorkspaceID:    r.WorkspaceID,
		Name:           r.Name,
		Description:    r.Description,
		MembersJSON:    r.MembersJSON,
		LeadAgentID:    r.LeadAgentID,
		SeedKey:        seedKey,
		Status:         status,
		CreatedAt:      r.CreatedAt.UTC(),
		UpdatedAt:      r.UpdatedAt.UTC(),
	}
}

func (TeamRepository) Create(ctx context.Context, tc tenancy.TenantContext, t team.Team) error {
	if t.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	status := t.Status
	if status == "" {
		status = team.StatusActive
	}
	members := t.MembersJSON
	if members == "" {
		members = "[]"
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO teams (id, organization_id, workspace_id, name, description, members_json, lead_agent_id, status, seed_key, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, tc.OrganizationID, t.WorkspaceID, t.Name, t.Description, members, t.LeadAgentID, status, nullableSeedKey(t.SeedKey), formatUTC(t.CreatedAt), formatUTC(t.UpdatedAt)); err != nil {
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.ErrCrossTenantAccess
		}
		if db.FailureOf(err) == db.UniqueViolation {
			return fmt.Errorf("%w: team seed key already exists", shared.ErrInvalidArgument)
		}
		return err
	}
	return nil
}

func (TeamRepository) Update(ctx context.Context, tc tenancy.TenantContext, t team.Team) error {
	if t.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	members := t.MembersJSON
	if members == "" {
		members = "[]"
	}
	res, err := db.Exec(ctx,
		`UPDATE teams SET name = ?, description = ?, members_json = ?, lead_agent_id = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ?`,
		t.Name, t.Description, members, t.LeadAgentID, formatUTC(t.UpdatedAt), tc.OrganizationID, t.ID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (TeamRepository) SetStatus(ctx context.Context, tc tenancy.TenantContext, teamID, status string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE teams SET status = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		status, formatUTC(updatedAt), tc.OrganizationID, teamID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (TeamRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, teamID string) (team.Team, error) {
	row, err := db.SelectOne[teamRow](ctx,
		`SELECT `+teamCols+` FROM teams t WHERE t.organization_id = ? AND t.id = ?`, tc.OrganizationID, teamID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return team.Team{}, shared.ErrNotFound
		}
		return team.Team{}, err
	}
	return row.toDomain(), nil
}

func (TeamRepository) List(ctx context.Context, tc tenancy.TenantContext) ([]team.Team, error) {
	rows, err := db.Select[teamRow](ctx,
		`SELECT `+teamCols+` FROM teams t WHERE t.organization_id = ? AND t.status = 'active' ORDER BY t.id ASC`, tc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]team.Team, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (TeamRepository) ListByProject(ctx context.Context, tc tenancy.TenantContext, projectID string) ([]team.Team, error) {
	rows, err := db.Select[teamRow](ctx,
		`SELECT `+teamCols+`
		 FROM teams t
		 INNER JOIN project_teams pt ON pt.organization_id = t.organization_id AND pt.team_id = t.id
		 WHERE t.organization_id = ? AND pt.project_id = ? AND t.status = 'active'
		 ORDER BY t.id ASC`, tc.OrganizationID, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]team.Team, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (TeamRepository) FindBySeedKey(ctx context.Context, tc tenancy.TenantContext, seedKey string) (team.Team, bool, error) {
	if strings.TrimSpace(seedKey) == "" {
		return team.Team{}, false, nil
	}
	row, err := db.SelectOne[teamRow](ctx,
		`SELECT `+teamCols+` FROM teams t WHERE t.organization_id = ? AND t.seed_key = ? LIMIT 1`, tc.OrganizationID, seedKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return team.Team{}, false, nil
		}
		return team.Team{}, false, err
	}
	return row.toDomain(), true, nil
}

func (r TeamRepository) StampSeedKeyByNames(ctx context.Context, tc tenancy.TenantContext, seedKey string, knownNames []string) (team.Team, bool, error) {
	if strings.TrimSpace(seedKey) == "" || len(knownNames) == 0 {
		return team.Team{}, false, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(knownNames)), ",")
	args := make([]any, 0, len(knownNames)+1)
	args = append(args, tc.OrganizationID)
	for _, name := range knownNames {
		args = append(args, name)
	}
	query := `SELECT id FROM teams WHERE organization_id = ? AND seed_key IS NULL AND name IN (` + placeholders + `)
		ORDER BY CASE WHEN status = 'active' THEN 0 ELSE 1 END, id ASC LIMIT 1`
	id, err := db.SelectOne[string](ctx, query, args...)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return team.Team{}, false, nil
		}
		return team.Team{}, false, err
	}
	if _, err := db.Exec(ctx,
		`UPDATE teams SET seed_key = ? WHERE organization_id = ? AND id = ? AND seed_key IS NULL`,
		seedKey, tc.OrganizationID, id); err != nil {
		return team.Team{}, false, err
	}
	return r.FindBySeedKey(ctx, tc, seedKey)
}

func (TeamRepository) LinkProject(ctx context.Context, tc tenancy.TenantContext, projectID, teamID string, createdAt time.Time) error {
	_, err := db.Exec(ctx,
		`INSERT INTO project_teams (organization_id, project_id, team_id, created_at) VALUES (?, ?, ?, ?)`,
		tc.OrganizationID, projectID, teamID, formatUTC(createdAt))
	if err != nil && db.FailureOf(err) == db.ForeignKeyViolation {
		return shared.ErrCrossTenantAccess
	}
	return err
}

// --- WorkflowRepository ---

type WorkflowRepository struct{}

var _ workflow.WorkflowRepository = WorkflowRepository{}

type wfTplRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	Name           string    `db:"name"`
	Description    string    `db:"description"`
	StagesJSON     string    `db:"stages_json"`
	SeedKey        *string   `db:"seed_key"`
	Status         string    `db:"status"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

const wfCols = `id, organization_id, name, description, stages_json, seed_key, status, created_at, updated_at`

func (r wfTplRow) toDomain() workflow.Template {
	seedKey := ""
	if r.SeedKey != nil {
		seedKey = *r.SeedKey
	}
	status := r.Status
	if status == "" {
		status = workflow.StatusActive
	}
	return workflow.Template{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		Name:           r.Name,
		Description:    r.Description,
		StagesJSON:     r.StagesJSON,
		SeedKey:        seedKey,
		Status:         status,
		CreatedAt:      r.CreatedAt.UTC(),
		UpdatedAt:      r.UpdatedAt.UTC(),
	}
}

func (WorkflowRepository) Create(ctx context.Context, tc tenancy.TenantContext, tpl workflow.Template) error {
	if tpl.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	status := tpl.Status
	if status == "" {
		status = workflow.StatusActive
	}
	stages := tpl.StagesJSON
	if stages == "" {
		stages = "[]"
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO workflow_templates (`+wfCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tpl.ID, tc.OrganizationID, tpl.Name, tpl.Description, stages, nullableSeedKey(tpl.SeedKey), status, formatUTC(tpl.CreatedAt), formatUTC(tpl.UpdatedAt)); err != nil {
		if db.FailureOf(err) == db.UniqueViolation {
			return fmt.Errorf("%w: workflow template name already exists", shared.ErrInvalidArgument)
		}
		return err
	}
	return nil
}

func (WorkflowRepository) Update(ctx context.Context, tc tenancy.TenantContext, tpl workflow.Template) error {
	if tpl.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	stages := tpl.StagesJSON
	if stages == "" {
		stages = "[]"
	}
	res, err := db.Exec(ctx,
		`UPDATE workflow_templates SET name = ?, description = ?, stages_json = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ?`,
		tpl.Name, tpl.Description, stages, formatUTC(tpl.UpdatedAt), tc.OrganizationID, tpl.ID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (WorkflowRepository) SetStatus(ctx context.Context, tc tenancy.TenantContext, templateID, status string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE workflow_templates SET status = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		status, formatUTC(updatedAt), tc.OrganizationID, templateID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (WorkflowRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, templateID string) (workflow.Template, error) {
	row, err := db.SelectOne[wfTplRow](ctx,
		`SELECT `+wfCols+` FROM workflow_templates WHERE organization_id = ? AND id = ?`, tc.OrganizationID, templateID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return workflow.Template{}, shared.ErrNotFound
		}
		return workflow.Template{}, err
	}
	return row.toDomain(), nil
}

func (WorkflowRepository) List(ctx context.Context, tc tenancy.TenantContext) ([]workflow.Template, error) {
	rows, err := db.Select[wfTplRow](ctx,
		`SELECT `+wfCols+` FROM workflow_templates WHERE organization_id = ? AND status = 'active' ORDER BY id ASC`, tc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]workflow.Template, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (WorkflowRepository) FindBySeedKey(ctx context.Context, tc tenancy.TenantContext, seedKey string) (workflow.Template, bool, error) {
	if strings.TrimSpace(seedKey) == "" {
		return workflow.Template{}, false, nil
	}
	row, err := db.SelectOne[wfTplRow](ctx,
		`SELECT `+wfCols+` FROM workflow_templates WHERE organization_id = ? AND seed_key = ? LIMIT 1`, tc.OrganizationID, seedKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return workflow.Template{}, false, nil
		}
		return workflow.Template{}, false, err
	}
	return row.toDomain(), true, nil
}

func (r WorkflowRepository) StampSeedKeyByNames(ctx context.Context, tc tenancy.TenantContext, seedKey string, knownNames []string) (workflow.Template, bool, error) {
	if strings.TrimSpace(seedKey) == "" || len(knownNames) == 0 {
		return workflow.Template{}, false, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(knownNames)), ",")
	args := make([]any, 0, len(knownNames)+1)
	args = append(args, tc.OrganizationID)
	for _, name := range knownNames {
		args = append(args, name)
	}
	query := `SELECT id FROM workflow_templates WHERE organization_id = ? AND seed_key IS NULL AND name IN (` + placeholders + `)
		ORDER BY CASE WHEN status = 'active' THEN 0 ELSE 1 END, id ASC LIMIT 1`
	id, err := db.SelectOne[string](ctx, query, args...)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return workflow.Template{}, false, nil
		}
		return workflow.Template{}, false, err
	}
	if _, err := db.Exec(ctx,
		`UPDATE workflow_templates SET seed_key = ? WHERE organization_id = ? AND id = ? AND seed_key IS NULL`,
		seedKey, tc.OrganizationID, id); err != nil {
		return workflow.Template{}, false, err
	}
	return r.FindBySeedKey(ctx, tc, seedKey)
}
