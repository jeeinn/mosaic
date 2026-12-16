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
	"mosaic/domain/tenancy"
)

const utcLayout = "2006-01-02T15:04:05.000Z"

func formatUTC(t time.Time) string {
	return t.UTC().Format(utcLayout)
}

func parseUTC(s string) time.Time {
	for _, layout := range []string{utcLayout, time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05.999999999-07:00", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// --- UserRepository ---

type UserRepository struct{}

var _ tenancy.UserRepository = UserRepository{}

type userRow struct {
	ID         string    `db:"id"`
	Name       string    `db:"name"`
	Email      string    `db:"email"`
	Password   string    `db:"password"`
	Locale     string    `db:"locale"`
	Timezone   string    `db:"timezone"`
	Appearance string    `db:"appearance"`
	CreatedAt  time.Time `db:"created_at"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func (r userRow) toDomain() tenancy.User {
	locale := r.Locale
	if locale == "" {
		locale = tenancy.DefaultLocale
	}
	timezone := r.Timezone
	if timezone == "" {
		timezone = tenancy.DefaultTimezone
	}
	appearance := r.Appearance
	if appearance == "" {
		appearance = tenancy.DefaultAppearance
	}
	return tenancy.User{
		ID:           r.ID,
		Name:         r.Name,
		Email:        r.Email,
		PasswordHash: r.Password,
		Locale:       locale,
		Timezone:     timezone,
		Appearance:   appearance,
		CreatedAt:    r.CreatedAt.UTC(),
		UpdatedAt:    r.UpdatedAt.UTC(),
	}
}

func (UserRepository) Create(ctx context.Context, u tenancy.User) error {
	locale := u.Locale
	if locale == "" {
		locale = tenancy.DefaultLocale
	}
	timezone := u.Timezone
	if timezone == "" {
		timezone = tenancy.DefaultTimezone
	}
	appearance := u.Appearance
	if appearance == "" {
		appearance = tenancy.DefaultAppearance
	}
	_, err := db.Exec(ctx,
		`INSERT INTO users (id, name, email, password, locale, timezone, appearance, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Name, u.Email, u.PasswordHash, locale, timezone, appearance, u.CreatedAt.UTC(), u.UpdatedAt.UTC(),
	)
	if err != nil {
		if db.FailureOf(err) == db.UniqueViolation {
			return fmt.Errorf("%w: email already registered", shared.ErrInvalidArgument)
		}
		return err
	}
	return nil
}

func (UserRepository) FindByEmail(ctx context.Context, email string) (tenancy.User, error) {
	row, err := db.SelectOne[userRow](ctx,
		`SELECT id, name, email, password, locale, timezone, appearance, created_at, updated_at FROM users WHERE email = ?`, email)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return tenancy.User{}, shared.ErrNotFound
		}
		return tenancy.User{}, err
	}
	return row.toDomain(), nil
}

func (UserRepository) FindByID(ctx context.Context, id string) (tenancy.User, error) {
	row, err := db.SelectOne[userRow](ctx,
		`SELECT id, name, email, password, locale, timezone, appearance, created_at, updated_at FROM users WHERE id = ?`, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return tenancy.User{}, shared.ErrNotFound
		}
		return tenancy.User{}, err
	}
	return row.toDomain(), nil
}

func (UserRepository) UpdateLocale(ctx context.Context, userID, locale string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE users SET locale = ?, updated_at = ? WHERE id = ?`,
		locale, updatedAt.UTC(), userID)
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

func (UserRepository) UpdatePreferences(ctx context.Context, userID, locale, timezone, appearance string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE users SET locale = ?, timezone = ?, appearance = ?, updated_at = ? WHERE id = ?`,
		locale, timezone, appearance, updatedAt.UTC(), userID)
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

// --- TenancyRepository ---

type TenancyRepository struct{}

var _ tenancy.TenancyRepository = TenancyRepository{}

type bootstrapRow struct {
	UserID                string    `db:"user_id"`
	DefaultOrganizationID string    `db:"default_organization_id"`
	DefaultWorkspaceID    string    `db:"default_workspace_id"`
	DefaultProjectID      string    `db:"default_project_id"`
	DefaultTeamID         string    `db:"default_team_id"`
	DefaultAgentID        string    `db:"default_agent_id"`
	BootstrappedAt        time.Time `db:"bootstrapped_at"`
}

func (TenancyRepository) FindBootstrapState(ctx context.Context, userID string) (tenancy.BootstrapState, bool, error) {
	row, err := db.SelectOne[bootstrapRow](ctx,
		`SELECT user_id, default_organization_id, default_workspace_id, default_project_id, default_team_id, default_agent_id, bootstrapped_at
		 FROM user_bootstrap_states WHERE user_id = ?`, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return tenancy.BootstrapState{}, false, nil
		}
		return tenancy.BootstrapState{}, false, err
	}
	return tenancy.BootstrapState{
		UserID:                row.UserID,
		DefaultOrganizationID: row.DefaultOrganizationID,
		DefaultWorkspaceID:    row.DefaultWorkspaceID,
		DefaultProjectID:      row.DefaultProjectID,
		DefaultTeamID:         row.DefaultTeamID,
		DefaultAgentID:        row.DefaultAgentID,
		BootstrappedAt:        row.BootstrappedAt.UTC(),
	}, true, nil
}

func (r TenancyRepository) InsertBootstrapBundle(
	ctx context.Context,
	org tenancy.Organization,
	member tenancy.OrganizationMember,
	ws tenancy.Workspace,
	proj tenancy.Project,
	agent tenancy.DefaultAgentSeed,
	team tenancy.DefaultTeamSeed,
	workflow tenancy.DefaultWorkflowSeed,
	state tenancy.BootstrapState,
) (bool, error) {
	// Re-check inside transaction so SQLite IMMEDIATE lock short-circuits cleanly without creating rows.
	if _, exists, err := r.FindBootstrapState(ctx, state.UserID); err != nil {
		return false, err
	} else if exists {
		return false, nil
	}

	// Execute all inserts inside an inner savepoint/tx; rollback atomically if PK race occurs on PG.
	var conflict bool
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		if _, err := db.Exec(txCtx,
			`INSERT INTO organizations (id, name, slug, created_by_user_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			org.ID, org.Name, org.Slug, org.CreatedByUserID, formatUTC(org.CreatedAt), formatUTC(org.UpdatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO organization_members (id, organization_id, user_id, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			member.ID, member.OrganizationID, member.UserID, string(member.Role), formatUTC(member.CreatedAt), formatUTC(member.UpdatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO workspaces (id, organization_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			ws.ID, ws.OrganizationID, ws.Name, formatUTC(ws.CreatedAt), formatUTC(ws.UpdatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO projects (id, organization_id, workspace_id, kind, name, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			proj.ID, proj.OrganizationID, proj.WorkspaceID, string(proj.Kind), proj.Name, proj.Description, formatUTC(proj.CreatedAt), formatUTC(proj.UpdatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO agents (id, organization_id, name, description, current_version_id, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 'active', ?, ?)`,
			agent.AgentID, agent.OrganizationID, agent.Name, agent.Description, agent.VersionID, formatUTC(agent.CreatedAt), formatUTC(agent.CreatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO agent_versions (id, organization_id, agent_id, version_number, instructions, model_name, capabilities_json, policies_json, payload_hash, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			agent.VersionID, agent.OrganizationID, agent.AgentID, 1, agent.Instructions, agent.ModelName, agent.CapabilitiesRaw, agent.PoliciesRaw, agent.PayloadHash, formatUTC(agent.CreatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO teams (id, organization_id, workspace_id, name, description, current_version_id, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, 'active', ?, ?)`,
			team.TeamID, team.OrganizationID, team.WorkspaceID, team.Name, team.Description, team.VersionID, formatUTC(team.CreatedAt), formatUTC(team.CreatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO team_versions (id, organization_id, team_id, version_number, members_json, lead_agent_id, payload_hash, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			team.VersionID, team.OrganizationID, team.TeamID, 1, team.MembersRaw, team.LeadAgentID, team.PayloadHash, formatUTC(team.CreatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO workflow_templates (id, organization_id, name, description, current_version_id, status, seed_key, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, 'active', ?, ?, ?)`,
			workflow.TemplateID, workflow.OrganizationID, workflow.Name, workflow.Description, workflow.VersionID, nullableSeedKey(workflow.SeedKey), formatUTC(workflow.CreatedAt), formatUTC(workflow.CreatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO workflow_versions (id, organization_id, workflow_template_id, version_number, stages_json, payload_hash, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			workflow.VersionID, workflow.OrganizationID, workflow.TemplateID, 1, workflow.StagesRaw, workflow.PayloadHash, formatUTC(workflow.CreatedAt)); err != nil {
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO user_bootstrap_states (user_id, default_organization_id, default_workspace_id, default_project_id, default_team_id, default_agent_id, bootstrapped_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			state.UserID, state.DefaultOrganizationID, state.DefaultWorkspaceID, state.DefaultProjectID, state.DefaultTeamID, state.DefaultAgentID, formatUTC(state.BootstrappedAt)); err != nil {
			if db.FailureOf(err) == db.UniqueViolation {
				conflict = true
				return errBootstrapRollback
			}
			return err
		}
		return nil
	})
	if errors.Is(err, errBootstrapRollback) && conflict {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

var errBootstrapRollback = errors.New("bootstrap pk conflict rollback")

// EnsureDefaultWorkflowTemplate backfills a default WorkflowTemplate for organizations that were
// created before workflows entered auto-provision (audit U-1). Dedupe follows the seed_key rule:
//  1. reuse an existing row with the same seed_key (including archived);
//  2. otherwise stamp seed_key onto an unstamped legacy row matching a known default name
//     (active preferred, then lowest id), without renaming it;
//  3. otherwise no-op when the organization already has any active template;
//  4. otherwise insert a new default template with seed_key.
func (r TenancyRepository) EnsureDefaultWorkflowTemplate(ctx context.Context, seed tenancy.DefaultWorkflowSeed) (bool, error) {
	var created bool
	err := db.Transaction(ctx, func(txCtx context.Context) error {
		if seed.SeedKey != "" {
			existingID, err := db.SelectOne[string](txCtx,
				`SELECT id FROM workflow_templates WHERE organization_id = ? AND seed_key = ? LIMIT 1`,
				seed.OrganizationID, seed.SeedKey)
			if err == nil && existingID != "" {
				return nil
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) && !isNotFound(err) {
				return err
			}
		}

		if seed.SeedKey != "" && len(seed.KnownNames) > 0 {
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(seed.KnownNames)), ",")
			args := make([]any, 0, len(seed.KnownNames)+1)
			args = append(args, seed.OrganizationID)
			for _, name := range seed.KnownNames {
				args = append(args, name)
			}
			query := `SELECT id FROM workflow_templates WHERE organization_id = ? AND seed_key IS NULL AND name IN (` + placeholders + `)
				ORDER BY CASE WHEN status = 'active' THEN 0 ELSE 1 END, id ASC LIMIT 1`
			legacyID, err := db.SelectOne[string](txCtx, query, args...)
			if err == nil && legacyID != "" {
				if _, err := db.Exec(txCtx,
					`UPDATE workflow_templates SET seed_key = ? WHERE organization_id = ? AND id = ? AND seed_key IS NULL`,
					seed.SeedKey, seed.OrganizationID, legacyID); err != nil {
					return err
				}
				return nil
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) && !isNotFound(err) {
				return err
			}
		}

		count, err := db.SelectOne[int64](txCtx,
			`SELECT COUNT(*) FROM workflow_templates WHERE organization_id = ? AND status = 'active'`,
			seed.OrganizationID)
		if err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO workflow_templates (id, organization_id, name, description, current_version_id, status, seed_key, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, 'active', ?, ?, ?)`,
			seed.TemplateID, seed.OrganizationID, seed.Name, seed.Description, seed.VersionID, nullableSeedKey(seed.SeedKey), formatUTC(seed.CreatedAt), formatUTC(seed.CreatedAt)); err != nil {
			if db.FailureOf(err) == db.UniqueViolation {
				return fmt.Errorf("%w: workflow template name already exists", shared.ErrInvalidArgument)
			}
			return err
		}
		if _, err := db.Exec(txCtx,
			`INSERT INTO workflow_versions (id, organization_id, workflow_template_id, version_number, stages_json, payload_hash, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?)`,
			seed.VersionID, seed.OrganizationID, seed.TemplateID, 1, seed.StagesRaw, seed.PayloadHash, formatUTC(seed.CreatedAt)); err != nil {
			return err
		}
		created = true
		return nil
	})
	return created, err
}

func nullableSeedKey(seedKey string) any {
	if seedKey == "" {
		return nil
	}
	return seedKey
}

type orgRow struct {
	ID              string    `db:"id"`
	Name            string    `db:"name"`
	Slug            string    `db:"slug"`
	CreatedByUserID string    `db:"created_by_user_id"`
	CreatedAt       time.Time `db:"created_at"`
	UpdatedAt       time.Time `db:"updated_at"`
}

func (TenancyRepository) CreateOrganization(ctx context.Context, org tenancy.Organization, owner tenancy.OrganizationMember) error {
	if _, err := db.Exec(ctx,
		`INSERT INTO organizations (id, name, slug, created_by_user_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		org.ID, org.Name, org.Slug, org.CreatedByUserID, org.CreatedAt.UTC(), org.UpdatedAt.UTC()); err != nil {
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO organization_members (id, organization_id, user_id, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		owner.ID, owner.OrganizationID, owner.UserID, string(owner.Role), owner.CreatedAt.UTC(), owner.UpdatedAt.UTC())
	return err
}

func (TenancyRepository) ListOrganizationsForUser(ctx context.Context, userID string) ([]tenancy.Organization, error) {
	rows, err := db.Select[orgRow](ctx,
		`SELECT o.id, o.name, o.slug, o.created_by_user_id, o.created_at, o.updated_at
		 FROM organizations o
		 INNER JOIN organization_members m ON m.organization_id = o.id
		 WHERE m.user_id = ?
		 ORDER BY o.id ASC`, userID)
	if err != nil {
		return nil, err
	}
	out := make([]tenancy.Organization, 0, len(rows))
	for _, r := range rows {
		out = append(out, tenancy.Organization{
			ID:              r.ID,
			Name:            r.Name,
			Slug:            r.Slug,
			CreatedByUserID: r.CreatedByUserID,
			CreatedAt:       r.CreatedAt.UTC(),
			UpdatedAt:       r.UpdatedAt.UTC(),
		})
	}
	return out, nil
}

type memberRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	UserID         string    `db:"user_id"`
	Role           string    `db:"role"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

func (TenancyRepository) FindMembership(ctx context.Context, orgID, userID string) (tenancy.OrganizationMember, error) {
	row, err := db.SelectOne[memberRow](ctx,
		`SELECT id, organization_id, user_id, role, created_at, updated_at
		 FROM organization_members WHERE organization_id = ? AND user_id = ?`, orgID, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return tenancy.OrganizationMember{}, shared.ErrNotFound
		}
		return tenancy.OrganizationMember{}, err
	}
	return tenancy.OrganizationMember{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		UserID:         row.UserID,
		Role:           tenancy.Role(row.Role),
		CreatedAt:      row.CreatedAt.UTC(),
		UpdatedAt:      row.UpdatedAt.UTC(),
	}, nil
}

func (TenancyRepository) FindMemberByID(ctx context.Context, tc tenancy.TenantContext, memberID string) (tenancy.OrganizationMember, error) {
	row, err := db.SelectOne[memberRow](ctx,
		`SELECT id, organization_id, user_id, role, created_at, updated_at
		 FROM organization_members WHERE organization_id = ? AND id = ?`, tc.OrganizationID, memberID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return tenancy.OrganizationMember{}, shared.ErrNotFound
		}
		return tenancy.OrganizationMember{}, err
	}
	return tenancy.OrganizationMember{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		UserID:         row.UserID,
		Role:           tenancy.Role(row.Role),
		CreatedAt:      row.CreatedAt.UTC(),
		UpdatedAt:      row.UpdatedAt.UTC(),
	}, nil
}

func (TenancyRepository) AddMember(ctx context.Context, member tenancy.OrganizationMember) error {
	_, err := db.Exec(ctx,
		`INSERT INTO organization_members (id, organization_id, user_id, role, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		member.ID, member.OrganizationID, member.UserID, string(member.Role), member.CreatedAt.UTC(), member.UpdatedAt.UTC())
	if err != nil && db.FailureOf(err) == db.UniqueViolation {
		return fmt.Errorf("%w: user is already a member", shared.ErrInvalidArgument)
	}
	return err
}

func (TenancyRepository) UpdateMemberRole(ctx context.Context, tc tenancy.TenantContext, memberID string, role tenancy.Role, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE organization_members SET role = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		string(role), updatedAt.UTC(), tc.OrganizationID, memberID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (TenancyRepository) RemoveMember(ctx context.Context, tc tenancy.TenantContext, memberID string) error {
	res, err := db.Exec(ctx,
		`DELETE FROM organization_members WHERE organization_id = ? AND id = ?`,
		tc.OrganizationID, memberID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (TenancyRepository) ListMembers(ctx context.Context, tc tenancy.TenantContext) ([]tenancy.OrganizationMember, error) {
	rows, err := db.Select[memberRow](ctx,
		`SELECT id, organization_id, user_id, role, created_at, updated_at
		 FROM organization_members WHERE organization_id = ? ORDER BY id ASC`, tc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]tenancy.OrganizationMember, 0, len(rows))
	for _, r := range rows {
		out = append(out, tenancy.OrganizationMember{
			ID:             r.ID,
			OrganizationID: r.OrganizationID,
			UserID:         r.UserID,
			Role:           tenancy.Role(r.Role),
			CreatedAt:      r.CreatedAt.UTC(),
			UpdatedAt:      r.UpdatedAt.UTC(),
		})
	}
	return out, nil
}

type workspaceRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	Name           string    `db:"name"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

func (TenancyRepository) CreateWorkspace(ctx context.Context, tc tenancy.TenantContext, ws tenancy.Workspace) error {
	if ws.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO workspaces (id, organization_id, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		ws.ID, tc.OrganizationID, ws.Name, ws.CreatedAt.UTC(), ws.UpdatedAt.UTC())
	return err
}

func (TenancyRepository) ListWorkspaces(ctx context.Context, tc tenancy.TenantContext) ([]tenancy.Workspace, error) {
	rows, err := db.Select[workspaceRow](ctx,
		`SELECT id, organization_id, name, created_at, updated_at
		 FROM workspaces WHERE organization_id = ? ORDER BY id ASC`, tc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]tenancy.Workspace, 0, len(rows))
	for _, r := range rows {
		out = append(out, tenancy.Workspace{
			ID:             r.ID,
			OrganizationID: r.OrganizationID,
			Name:           r.Name,
			CreatedAt:      r.CreatedAt.UTC(),
			UpdatedAt:      r.UpdatedAt.UTC(),
		})
	}
	return out, nil
}

type projectRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	WorkspaceID    string    `db:"workspace_id"`
	Kind           string    `db:"kind"`
	Name           string    `db:"name"`
	Description    string    `db:"description"`
	Status         string    `db:"status"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

func (TenancyRepository) CreateProject(ctx context.Context, tc tenancy.TenantContext, proj tenancy.Project) error {
	if proj.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	status := proj.Status
	if status == "" {
		status = tenancy.ProjectStatusActive
	}
	_, err := db.Exec(ctx,
		`INSERT INTO projects (id, organization_id, workspace_id, kind, name, description, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		proj.ID, tc.OrganizationID, proj.WorkspaceID, string(proj.Kind), proj.Name, proj.Description, status, proj.CreatedAt.UTC(), proj.UpdatedAt.UTC())
	if err != nil && db.FailureOf(err) == db.ForeignKeyViolation {
		return shared.ErrCrossTenantAccess
	}
	return err
}

func projectFromRow(r projectRow) tenancy.Project {
	return tenancy.Project{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		WorkspaceID:    r.WorkspaceID,
		Kind:           tenancy.ProjectKind(r.Kind),
		Name:           r.Name,
		Description:    r.Description,
		Status:         r.Status,
		CreatedAt:      r.CreatedAt.UTC(),
		UpdatedAt:      r.UpdatedAt.UTC(),
	}
}

func (TenancyRepository) FindProject(ctx context.Context, tc tenancy.TenantContext, projectID string) (tenancy.Project, error) {
	row, err := db.SelectOne[projectRow](ctx,
		`SELECT id, organization_id, workspace_id, kind, name, description, status, created_at, updated_at
		 FROM projects WHERE organization_id = ? AND id = ?`, tc.OrganizationID, projectID)
	if err != nil {
		if isNotFound(err) || errors.Is(err, sql.ErrNoRows) {
			return tenancy.Project{}, shared.ErrNotFound
		}
		return tenancy.Project{}, err
	}
	return projectFromRow(row), nil
}

// UpdateProject edits name/description only; kind is immutable after creation (DOMAIN-MODEL §4.1a).
func (TenancyRepository) UpdateProject(ctx context.Context, tc tenancy.TenantContext, projectID, name, description string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE projects SET name = ?, description = ?, updated_at = ?
		 WHERE organization_id = ? AND id = ?`,
		name, description, updatedAt.UTC(), tc.OrganizationID, projectID)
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

func (TenancyRepository) UpdateWorkspaceName(ctx context.Context, tc tenancy.TenantContext, workspaceID, name string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE workspaces SET name = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		name, updatedAt.UTC(), tc.OrganizationID, workspaceID)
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

func (TenancyRepository) SetProjectStatus(ctx context.Context, tc tenancy.TenantContext, projectID, status string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE projects SET status = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		status, updatedAt.UTC(), tc.OrganizationID, projectID)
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

func (TenancyRepository) DeleteProject(ctx context.Context, tc tenancy.TenantContext, projectID string) error {
	res, err := db.Exec(ctx,
		`DELETE FROM projects WHERE organization_id = ? AND id = ?`, tc.OrganizationID, projectID)
	if err != nil {
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.ErrStateConflict
		}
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

// CountProjectReferences counts missions + documents + artifacts + project_repos
// rows that point at the project (D1: delete only while empty).
func (TenancyRepository) CountProjectReferences(ctx context.Context, tc tenancy.TenantContext, projectID string) (int64, error) {
	return db.SelectOne[int64](ctx,
		`SELECT (SELECT COUNT(*) FROM missions WHERE organization_id = ? AND project_id = ?)
		      + (SELECT COUNT(*) FROM documents WHERE organization_id = ? AND project_id = ?)
		      + (SELECT COUNT(*) FROM artifacts WHERE organization_id = ? AND project_id = ?)
		      + (SELECT COUNT(*) FROM project_repos WHERE organization_id = ? AND project_id = ?)`,
		tc.OrganizationID, projectID, tc.OrganizationID, projectID, tc.OrganizationID, projectID, tc.OrganizationID, projectID)
}

func (TenancyRepository) ListProjects(ctx context.Context, tc tenancy.TenantContext, workspaceID string) ([]tenancy.Project, error) {
	var (
		rows []projectRow
		err  error
	)
	if strings.TrimSpace(workspaceID) != "" {
		rows, err = db.Select[projectRow](ctx,
			`SELECT id, organization_id, workspace_id, kind, name, description, status, created_at, updated_at
			 FROM projects WHERE organization_id = ? AND workspace_id = ? ORDER BY id ASC`, tc.OrganizationID, workspaceID)
	} else {
		rows, err = db.Select[projectRow](ctx,
			`SELECT id, organization_id, workspace_id, kind, name, description, status, created_at, updated_at
			 FROM projects WHERE organization_id = ? ORDER BY id ASC`, tc.OrganizationID)
	}
	if err != nil {
		return nil, err
	}
	out := make([]tenancy.Project, 0, len(rows))
	for _, r := range rows {
		out = append(out, projectFromRow(r))
	}
	return out, nil
}

type projectRepoRow struct {
	ID                 string    `db:"id"`
	OrganizationID     string    `db:"organization_id"`
	ProjectID          string    `db:"project_id"`
	CloneURL           string    `db:"clone_url"`
	SecretID           string    `db:"secret_id"`
	DeployCredentialID string    `db:"deploy_credential_id"`
	CreatedAt          time.Time `db:"created_at"`
}

func (TenancyRepository) EnsureProjectRepo(ctx context.Context, tc tenancy.TenantContext, repo tenancy.ProjectRepo) (tenancy.ProjectRepo, error) {
	if repo.OrganizationID != tc.OrganizationID {
		return tenancy.ProjectRepo{}, shared.ErrCrossTenantAccess
	}
	load := func() (tenancy.ProjectRepo, error) {
		row, err := db.SelectOne[projectRepoRow](ctx,
			`SELECT id, organization_id, project_id, clone_url, secret_id, deploy_credential_id, created_at
			 FROM project_repos WHERE organization_id = ? AND project_id = ? AND clone_url = ?`,
			tc.OrganizationID, repo.ProjectID, repo.CloneURL)
		if err != nil {
			return tenancy.ProjectRepo{}, err
		}
		return projectRepoFromRow(row), nil
	}
	existing, err := load()
	if err == nil {
		if repo.SecretID != existing.SecretID || repo.DeployCredentialID != existing.DeployCredentialID {
			if _, err := db.Exec(ctx,
				`UPDATE project_repos SET secret_id = ?, deploy_credential_id = ? WHERE organization_id = ? AND id = ?`,
				repo.SecretID, repo.DeployCredentialID, tc.OrganizationID, existing.ID); err != nil {
				return tenancy.ProjectRepo{}, err
			}
			existing.SecretID = repo.SecretID
			existing.DeployCredentialID = repo.DeployCredentialID
		}
		return existing, nil
	}
	if !isNotFound(err) && !errors.Is(err, sql.ErrNoRows) {
		return tenancy.ProjectRepo{}, err
	}
	_, err = db.Exec(ctx,
		`INSERT INTO project_repos (id, organization_id, project_id, clone_url, secret_id, deploy_credential_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		repo.ID, tc.OrganizationID, repo.ProjectID, repo.CloneURL, repo.SecretID, repo.DeployCredentialID, repo.CreatedAt.UTC())
	if err != nil {
		if db.IsUniqueViolation(err) {
			return load()
		}
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return tenancy.ProjectRepo{}, shared.ErrCrossTenantAccess
		}
		return tenancy.ProjectRepo{}, err
	}
	repo.OrganizationID = tc.OrganizationID
	return repo, nil
}

func projectRepoFromRow(row projectRepoRow) tenancy.ProjectRepo {
	return tenancy.ProjectRepo{
		ID:                 row.ID,
		OrganizationID:     row.OrganizationID,
		ProjectID:          row.ProjectID,
		CloneURL:           row.CloneURL,
		SecretID:           row.SecretID,
		DeployCredentialID: row.DeployCredentialID,
		CreatedAt:          row.CreatedAt.UTC(),
	}
}

func (TenancyRepository) ListProjectRepos(ctx context.Context, tc tenancy.TenantContext, projectID string) ([]tenancy.ProjectRepo, error) {
	rows, err := db.Select[projectRepoRow](ctx,
		`SELECT id, organization_id, project_id, clone_url, secret_id, deploy_credential_id, created_at
		 FROM project_repos WHERE organization_id = ? AND project_id = ? ORDER BY id ASC`,
		tc.OrganizationID, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]tenancy.ProjectRepo, 0, len(rows))
	for _, r := range rows {
		out = append(out, projectRepoFromRow(r))
	}
	return out, nil
}

func (TenancyRepository) FindProjectRepo(ctx context.Context, tc tenancy.TenantContext, repoID string) (tenancy.ProjectRepo, error) {
	row, err := db.SelectOne[projectRepoRow](ctx,
		`SELECT id, organization_id, project_id, clone_url, secret_id, deploy_credential_id, created_at
		 FROM project_repos WHERE organization_id = ? AND id = ?`, tc.OrganizationID, repoID)
	if err != nil {
		if isNotFound(err) || errors.Is(err, sql.ErrNoRows) {
			return tenancy.ProjectRepo{}, shared.ErrNotFound
		}
		return tenancy.ProjectRepo{}, err
	}
	return projectRepoFromRow(row), nil
}

func (TenancyRepository) DeleteProjectRepo(ctx context.Context, tc tenancy.TenantContext, repoID string) error {
	res, err := db.Exec(ctx,
		`DELETE FROM project_repos WHERE organization_id = ? AND id = ?`, tc.OrganizationID, repoID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	var nf *db.NotFoundError
	return errors.As(err, &nf) || strings.Contains(strings.ToLower(err.Error()), "no rows")
}

type deployCredentialRow struct {
	ID              string    `db:"id"`
	OrganizationID  string    `db:"organization_id"`
	ScopeType       string    `db:"scope_type"`
	ScopeID         string    `db:"scope_id"`
	Name            string    `db:"name"`
	PublicKey       string    `db:"public_key"`
	Fingerprint     string    `db:"fingerprint"`
	SecretID        string    `db:"secret_id"`
	HostFingerprint string    `db:"host_fingerprint"`
	Status          string    `db:"status"`
	CreatedAt       time.Time `db:"created_at"`
	UpdatedAt       time.Time `db:"updated_at"`
}

func deployCredentialFromRow(row deployCredentialRow) tenancy.DeployCredential {
	return tenancy.DeployCredential{
		ID:              row.ID,
		OrganizationID:  row.OrganizationID,
		ScopeType:       tenancy.DeployCredentialScope(row.ScopeType),
		ScopeID:         row.ScopeID,
		Name:            row.Name,
		PublicKey:       row.PublicKey,
		Fingerprint:     row.Fingerprint,
		SecretID:        row.SecretID,
		HostFingerprint: row.HostFingerprint,
		Status:          row.Status,
		CreatedAt:       row.CreatedAt.UTC(),
		UpdatedAt:       row.UpdatedAt.UTC(),
	}
}

func (TenancyRepository) CreateDeployCredential(ctx context.Context, tc tenancy.TenantContext, cred tenancy.DeployCredential) error {
	if cred.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	_, err := db.Exec(ctx,
		`INSERT INTO deploy_credentials (id, organization_id, scope_type, scope_id, name, public_key, fingerprint, secret_id, host_fingerprint, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cred.ID, tc.OrganizationID, string(cred.ScopeType), cred.ScopeID, cred.Name, cred.PublicKey, cred.Fingerprint,
		cred.SecretID, cred.HostFingerprint, cred.Status, cred.CreatedAt.UTC(), cred.UpdatedAt.UTC())
	if err != nil {
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.ErrCrossTenantAccess
		}
		return err
	}
	return nil
}

func (TenancyRepository) ListDeployCredentials(ctx context.Context, tc tenancy.TenantContext, scopeType tenancy.DeployCredentialScope, scopeID string) ([]tenancy.DeployCredential, error) {
	rows, err := db.Select[deployCredentialRow](ctx,
		`SELECT id, organization_id, scope_type, scope_id, name, public_key, fingerprint, secret_id, host_fingerprint, status, created_at, updated_at
		 FROM deploy_credentials WHERE organization_id = ? AND scope_type = ? AND scope_id = ? AND status = 'active' ORDER BY id ASC`,
		tc.OrganizationID, string(scopeType), scopeID)
	if err != nil {
		return nil, err
	}
	out := make([]tenancy.DeployCredential, 0, len(rows))
	for _, r := range rows {
		out = append(out, deployCredentialFromRow(r))
	}
	return out, nil
}

func (TenancyRepository) FindDeployCredential(ctx context.Context, tc tenancy.TenantContext, id string) (tenancy.DeployCredential, error) {
	row, err := db.SelectOne[deployCredentialRow](ctx,
		`SELECT id, organization_id, scope_type, scope_id, name, public_key, fingerprint, secret_id, host_fingerprint, status, created_at, updated_at
		 FROM deploy_credentials WHERE organization_id = ? AND id = ?`, tc.OrganizationID, id)
	if err != nil {
		if isNotFound(err) || errors.Is(err, sql.ErrNoRows) {
			return tenancy.DeployCredential{}, shared.ErrNotFound
		}
		return tenancy.DeployCredential{}, err
	}
	return deployCredentialFromRow(row), nil
}

func (TenancyRepository) FindDefaultDeployCredential(ctx context.Context, tc tenancy.TenantContext, scopeType tenancy.DeployCredentialScope, scopeID string) (tenancy.DeployCredential, bool, error) {
	list, err := (TenancyRepository{}).ListDeployCredentials(ctx, tc, scopeType, scopeID)
	if err != nil {
		return tenancy.DeployCredential{}, false, err
	}
	if len(list) == 0 {
		return tenancy.DeployCredential{}, false, nil
	}
	return list[0], true, nil
}

func (TenancyRepository) RevokeDeployCredential(ctx context.Context, tc tenancy.TenantContext, id string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE deploy_credentials SET status = 'revoked', updated_at = ? WHERE organization_id = ? AND id = ? AND status = 'active'`,
		updatedAt.UTC(), tc.OrganizationID, id)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}
