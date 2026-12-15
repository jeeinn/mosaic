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
	ID               string    `db:"id"`
	OrganizationID   string    `db:"organization_id"`
	WorkspaceID      string    `db:"workspace_id"`
	Name             string    `db:"name"`
	Description      string    `db:"description"`
	CurrentVersionID *string   `db:"current_version_id"`
	SeedKey          *string   `db:"seed_key"`
	Status           string    `db:"status"`
	CreatedAt        time.Time `db:"created_at"`
	UpdatedAt        time.Time `db:"updated_at"`
}

func (r teamRow) toDomain() team.Team {
	curVer := ""
	if r.CurrentVersionID != nil {
		curVer = *r.CurrentVersionID
	}
	seedKey := ""
	if r.SeedKey != nil {
		seedKey = *r.SeedKey
	}
	status := r.Status
	if status == "" {
		status = team.StatusActive
	}
	return team.Team{
		ID:               r.ID,
		OrganizationID:   r.OrganizationID,
		WorkspaceID:      r.WorkspaceID,
		Name:             r.Name,
		Description:      r.Description,
		CurrentVersionID: curVer,
		SeedKey:          seedKey,
		Status:           status,
		CreatedAt:        r.CreatedAt.UTC(),
		UpdatedAt:        r.UpdatedAt.UTC(),
	}
}

type teamVerRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	TeamID         string    `db:"team_id"`
	VersionNumber  int64     `db:"version_number"`
	MembersJSON    string    `db:"members_json"`
	LeadAgentID    string    `db:"lead_agent_id"`
	PayloadHash    string    `db:"payload_hash"`
	CreatedAt      time.Time `db:"created_at"`
}

func (r teamVerRow) toDomain() team.TeamVersion {
	return team.TeamVersion{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		TeamID:         r.TeamID,
		VersionNumber:  int(r.VersionNumber),
		MembersJSON:    r.MembersJSON,
		LeadAgentID:    r.LeadAgentID,
		PayloadHash:    r.PayloadHash,
		CreatedAt:      r.CreatedAt.UTC(),
	}
}

func (TeamRepository) CreateWithVersion(ctx context.Context, tc tenancy.TenantContext, t team.Team, v team.TeamVersion) error {
	if t.OrganizationID != tc.OrganizationID || v.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	status := t.Status
	if status == "" {
		status = team.StatusActive
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO teams (id, organization_id, workspace_id, name, description, current_version_id, status, seed_key, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, tc.OrganizationID, t.WorkspaceID, t.Name, t.Description, t.CurrentVersionID, status, nullableSeedKey(t.SeedKey), t.CreatedAt.UTC(), t.UpdatedAt.UTC()); err != nil {
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.ErrCrossTenantAccess
		}
		if db.FailureOf(err) == db.UniqueViolation {
			return fmt.Errorf("%w: team seed key already exists", shared.ErrInvalidArgument)
		}
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO team_versions (id, organization_id, team_id, version_number, members_json, lead_agent_id, payload_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, tc.OrganizationID, v.TeamID, v.VersionNumber, v.MembersJSON, v.LeadAgentID, v.PayloadHash, v.CreatedAt.UTC())
	return err
}

func (TeamRepository) AppendVersion(ctx context.Context, tc tenancy.TenantContext, teamID, name, description string, v team.TeamVersion, updatedAt time.Time) error {
	if v.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO team_versions (id, organization_id, team_id, version_number, members_json, lead_agent_id, payload_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, tc.OrganizationID, teamID, v.VersionNumber, v.MembersJSON, v.LeadAgentID, v.PayloadHash, v.CreatedAt.UTC()); err != nil {
		return err
	}
	res, err := db.Exec(ctx,
		`UPDATE teams SET name = ?, description = ?, current_version_id = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		name, description, v.ID, updatedAt.UTC(), tc.OrganizationID, teamID)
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
		status, updatedAt.UTC(), tc.OrganizationID, teamID)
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
		`SELECT id, organization_id, workspace_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM teams WHERE organization_id = ? AND id = ?`, tc.OrganizationID, teamID)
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
		`SELECT id, organization_id, workspace_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM teams WHERE organization_id = ? AND status = 'active' ORDER BY id ASC`, tc.OrganizationID)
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
		`SELECT t.id, t.organization_id, t.workspace_id, t.name, t.description, t.current_version_id, t.seed_key, t.status, t.created_at, t.updated_at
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
		`SELECT id, organization_id, workspace_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM teams WHERE organization_id = ? AND seed_key = ? LIMIT 1`, tc.OrganizationID, seedKey)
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

func (TeamRepository) FindVersionByID(ctx context.Context, tc tenancy.TenantContext, versionID string) (team.TeamVersion, error) {
	row, err := db.SelectOne[teamVerRow](ctx,
		`SELECT id, organization_id, team_id, version_number, members_json, lead_agent_id, payload_hash, created_at
		 FROM team_versions WHERE organization_id = ? AND id = ?`, tc.OrganizationID, versionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return team.TeamVersion{}, shared.ErrNotFound
		}
		return team.TeamVersion{}, err
	}
	return row.toDomain(), nil
}

func (TeamRepository) ListVersions(ctx context.Context, tc tenancy.TenantContext, teamID string) ([]team.TeamVersion, error) {
	rows, err := db.Select[teamVerRow](ctx,
		`SELECT id, organization_id, team_id, version_number, members_json, lead_agent_id, payload_hash, created_at
		 FROM team_versions WHERE organization_id = ? AND team_id = ? ORDER BY version_number ASC`, tc.OrganizationID, teamID)
	if err != nil {
		return nil, err
	}
	out := make([]team.TeamVersion, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (TeamRepository) LinkProject(ctx context.Context, tc tenancy.TenantContext, projectID, teamID string, createdAt time.Time) error {
	_, err := db.Exec(ctx,
		`INSERT INTO project_teams (organization_id, project_id, team_id, created_at) VALUES (?, ?, ?, ?)`,
		tc.OrganizationID, projectID, teamID, createdAt.UTC())
	if err != nil && db.FailureOf(err) == db.ForeignKeyViolation {
		return shared.ErrCrossTenantAccess
	}
	return err
}

// --- WorkflowRepository ---

type WorkflowRepository struct{}

var _ workflow.WorkflowRepository = WorkflowRepository{}

type wfTplRow struct {
	ID               string    `db:"id"`
	OrganizationID   string    `db:"organization_id"`
	Name             string    `db:"name"`
	Description      string    `db:"description"`
	CurrentVersionID *string   `db:"current_version_id"`
	SeedKey          *string   `db:"seed_key"`
	Status           string    `db:"status"`
	CreatedAt        time.Time `db:"created_at"`
	UpdatedAt        time.Time `db:"updated_at"`
}

func (r wfTplRow) toDomain() workflow.Template {
	cur := ""
	if r.CurrentVersionID != nil {
		cur = *r.CurrentVersionID
	}
	seedKey := ""
	if r.SeedKey != nil {
		seedKey = *r.SeedKey
	}
	status := r.Status
	if status == "" {
		status = workflow.StatusActive
	}
	return workflow.Template{
		ID:               r.ID,
		OrganizationID:   r.OrganizationID,
		Name:             r.Name,
		Description:      r.Description,
		CurrentVersionID: cur,
		SeedKey:          seedKey,
		Status:           status,
		CreatedAt:        r.CreatedAt.UTC(),
		UpdatedAt:        r.UpdatedAt.UTC(),
	}
}

type wfVerRow struct {
	ID                 string    `db:"id"`
	OrganizationID     string    `db:"organization_id"`
	WorkflowTemplateID string    `db:"workflow_template_id"`
	VersionNumber      int64     `db:"version_number"`
	StagesJSON         string    `db:"stages_json"`
	PayloadHash        string    `db:"payload_hash"`
	CreatedAt          time.Time `db:"created_at"`
}

func (r wfVerRow) toDomain() workflow.Version {
	return workflow.Version{
		ID:                 r.ID,
		OrganizationID:     r.OrganizationID,
		WorkflowTemplateID: r.WorkflowTemplateID,
		VersionNumber:      int(r.VersionNumber),
		StagesJSON:         r.StagesJSON,
		PayloadHash:        r.PayloadHash,
		CreatedAt:          r.CreatedAt.UTC(),
	}
}

func (WorkflowRepository) CreateWithVersion(ctx context.Context, tc tenancy.TenantContext, tpl workflow.Template, v workflow.Version) error {
	if tpl.OrganizationID != tc.OrganizationID || v.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	status := tpl.Status
	if status == "" {
		status = workflow.StatusActive
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO workflow_templates (id, organization_id, name, description, current_version_id, status, seed_key, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tpl.ID, tc.OrganizationID, tpl.Name, tpl.Description, tpl.CurrentVersionID, status, nullableSeedKey(tpl.SeedKey), tpl.CreatedAt.UTC(), tpl.UpdatedAt.UTC()); err != nil {
		if db.FailureOf(err) == db.UniqueViolation {
			return fmt.Errorf("%w: workflow template name already exists", shared.ErrInvalidArgument)
		}
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO workflow_versions (id, organization_id, workflow_template_id, version_number, stages_json, payload_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		v.ID, tc.OrganizationID, v.WorkflowTemplateID, v.VersionNumber, v.StagesJSON, v.PayloadHash, v.CreatedAt.UTC())
	return err
}

func (WorkflowRepository) AppendVersion(ctx context.Context, tc tenancy.TenantContext, templateID, name, description string, v workflow.Version, updatedAt time.Time) error {
	if v.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO workflow_versions (id, organization_id, workflow_template_id, version_number, stages_json, payload_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		v.ID, tc.OrganizationID, templateID, v.VersionNumber, v.StagesJSON, v.PayloadHash, v.CreatedAt.UTC()); err != nil {
		return err
	}
	res, err := db.Exec(ctx,
		`UPDATE workflow_templates SET name = ?, description = ?, current_version_id = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		name, description, v.ID, updatedAt.UTC(), tc.OrganizationID, templateID)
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
		status, updatedAt.UTC(), tc.OrganizationID, templateID)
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
		`SELECT id, organization_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM workflow_templates WHERE organization_id = ? AND id = ?`, tc.OrganizationID, templateID)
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
		`SELECT id, organization_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM workflow_templates WHERE organization_id = ? AND status = 'active' ORDER BY id ASC`, tc.OrganizationID)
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
		`SELECT id, organization_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM workflow_templates WHERE organization_id = ? AND seed_key = ? LIMIT 1`, tc.OrganizationID, seedKey)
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

func (WorkflowRepository) FindVersionByID(ctx context.Context, tc tenancy.TenantContext, versionID string) (workflow.Version, error) {
	row, err := db.SelectOne[wfVerRow](ctx,
		`SELECT id, organization_id, workflow_template_id, version_number, stages_json, payload_hash, created_at
		 FROM workflow_versions WHERE organization_id = ? AND id = ?`, tc.OrganizationID, versionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return workflow.Version{}, shared.ErrNotFound
		}
		return workflow.Version{}, err
	}
	return row.toDomain(), nil
}

func (WorkflowRepository) ListVersions(ctx context.Context, tc tenancy.TenantContext, templateID string) ([]workflow.Version, error) {
	rows, err := db.Select[wfVerRow](ctx,
		`SELECT id, organization_id, workflow_template_id, version_number, stages_json, payload_hash, created_at
		 FROM workflow_versions WHERE organization_id = ? AND workflow_template_id = ? ORDER BY version_number ASC`, tc.OrganizationID, templateID)
	if err != nil {
		return nil, err
	}
	out := make([]workflow.Version, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}
