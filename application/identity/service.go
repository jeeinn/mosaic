package identity

import (
	"context"
	"fmt"
	"strings"
	"time"

	appgov "mosaic/application/governance"
	"mosaic/application/localization"
	"mosaic/application/ports"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

type RegisterInput struct {
	Name     string
	Email    string
	Password string
	Locale   string
}

type UserPreferences struct {
	Locale     string `json:"locale"`
	Timezone   string `json:"timezone"`
	Appearance string `json:"appearance"`
}

type AuthResult struct {
	User      tenancy.User           `json:"user"`
	Bootstrap tenancy.BootstrapState `json:"bootstrap"`
}

type Service struct {
	tx      ports.TxManager
	clock   ports.Clock
	hasher  ports.PasswordHasher
	users   tenancy.UserRepository
	tenancy tenancy.TenancyRepository
	gov     *appgov.Service
}

func NewService(
	tx ports.TxManager,
	clock ports.Clock,
	hasher ports.PasswordHasher,
	users tenancy.UserRepository,
	tenancyRepo tenancy.TenancyRepository,
	gov *appgov.Service,
) *Service {
	return &Service{
		tx:      tx,
		clock:   clock,
		hasher:  hasher,
		users:   users,
		tenancy: tenancyRepo,
		gov:     gov,
	}
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (AuthResult, error) {
	locale, err := tenancy.NormalizeLocale(in.Locale)
	if err != nil {
		return AuthResult{}, err
	}
	name := strings.TrimSpace(in.Name)
	email := strings.TrimSpace(strings.ToLower(in.Email))
	if name == "" || email == "" || !strings.Contains(email, "@") || len(in.Password) < 8 {
		return AuthResult{}, fmt.Errorf("%w: valid name, email, and password (min 8 chars) required", shared.ErrInvalidArgument)
	}

	hashed, err := s.hasher.Make(ctx, in.Password)
	if err != nil {
		return AuthResult{}, err
	}

	now := s.clock.NowUTC()
	user := tenancy.User{
		ID:           shared.NewID(shared.PrefixUser),
		Name:         name,
		Email:        email,
		PasswordHash: hashed,
		Locale:       locale,
		Timezone:     tenancy.DefaultTimezone,
		Appearance:   tenancy.DefaultAppearance,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := s.users.Create(ctx, user); err != nil {
		return AuthResult{}, err
	}

	boot, err := s.EnsureAutoProvision(ctx, user)
	if err != nil {
		return AuthResult{}, err
	}

	_ = s.gov.AppendAuditLog(ctx, boot.DefaultOrganizationID, user.ID, "user.registered", "user", user.ID, "success", tenancy.RequestIDFromContext(ctx), map[string]any{
		"email": user.Email,
	})

	return AuthResult{User: user, Bootstrap: boot}, nil
}

func (s *Service) Authenticate(ctx context.Context, email, password string) (AuthResult, error) {
	normEmail := strings.TrimSpace(strings.ToLower(email))
	if normEmail == "" || password == "" {
		return AuthResult{}, shared.ErrUnauthorized
	}

	user, err := s.users.FindByEmail(ctx, normEmail)
	if err != nil {
		return AuthResult{}, shared.ErrUnauthorized
	}
	if !s.hasher.Check(password, user.PasswordHash) {
		return AuthResult{}, shared.ErrUnauthorized
	}

	boot, err := s.EnsureAutoProvision(ctx, user)
	if err != nil {
		return AuthResult{}, err
	}

	_ = s.gov.AppendAuditLog(ctx, boot.DefaultOrganizationID, user.ID, "user.logged_in", "user", user.ID, "success", tenancy.RequestIDFromContext(ctx), map[string]any{
		"email": user.Email,
	})

	return AuthResult{User: user, Bootstrap: boot}, nil
}

// EnsureAutoProvision idempotently initializes Default Organization, Workspace, Project (research),
// Team, and 1 default Agent inside a single transaction guarded by user_bootstrap_states PK
// (SSOT: PRD.md §3.1, DOMAIN-MODEL.md §4.3).
func (s *Service) EnsureAutoProvision(ctx context.Context, user tenancy.User) (tenancy.BootstrapState, error) {
	locale := tenancy.ResolveLocale(user.Locale)
	if existing, ok, err := s.tenancy.FindBootstrapState(ctx, user.ID); err != nil {
		return tenancy.BootstrapState{}, err
	} else if ok {
		// Users bootstrapped before workflows were provisioned get an idempotent backfill so the
		// 「新建任务」wizard is never a dead end (audit U-1). Best-effort: a failure must not block login.
		seed, seedErr := defaultWorkflowSeed(existing.DefaultOrganizationID, existing.DefaultAgentID, s.clock.NowUTC(), locale)
		if seedErr != nil {
			return tenancy.BootstrapState{}, seedErr
		}
		if _, backfillErr := s.tenancy.EnsureDefaultWorkflowTemplate(ctx, seed); backfillErr != nil {
			_ = s.gov.AppendAuditLog(ctx, existing.DefaultOrganizationID, user.ID, "tenancy.workflow_backfill_failed", "organization", existing.DefaultOrganizationID, "failure", tenancy.RequestIDFromContext(ctx), map[string]any{
				"error": backfillErr.Error(),
			})
		}
		return existing, nil
	}

	now := s.clock.NowUTC()
	seedText := localization.SeedTextFor(locale)
	orgID := shared.NewID(shared.PrefixOrganization)
	wsID := shared.NewID(shared.PrefixWorkspace)
	projID := shared.NewID(shared.PrefixProject)
	agentID := shared.NewID(shared.PrefixAgent)
	agentVerID := shared.NewID(shared.PrefixAgentVersion)
	teamID := shared.NewID(shared.PrefixTeam)
	teamVerID := shared.NewID(shared.PrefixTeamVersion)

	org := tenancy.Organization{
		ID:              orgID,
		Name:            localization.OrganizationName(locale, user.Name),
		Slug:            "org-" + strings.ToLower(orgID[len("org_"):]),
		CreatedByUserID: user.ID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	member := tenancy.OrganizationMember{
		ID:             shared.NewID(shared.PrefixMember),
		OrganizationID: orgID,
		UserID:         user.ID,
		Role:           tenancy.RoleOwner,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	ws := tenancy.Workspace{
		ID:             wsID,
		OrganizationID: orgID,
		Name:           seedText.WorkspaceName,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	proj := tenancy.Project{
		ID:             projID,
		OrganizationID: orgID,
		WorkspaceID:    wsID,
		Kind:           tenancy.ProjectKindResearch,
		Name:           seedText.ProjectName,
		Description:    seedText.ProjectDescription,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	agentPayload := map[string]any{
		"agent_id":     agentID,
		"version":      1,
		"instructions": "You are Mosaic's default Research & General Assistant Agent. Deliver concise, well-cited Markdown answers.",
		"model_name":   "default",
		"capabilities": []string{"research", "writing", "summarization"},
		"policies":     map[string]any{"allowed_tools": []string{"project.read", "artifact.markdown.create"}},
	}
	agentHash, _, err := shared.PayloadHash(agentPayload)
	if err != nil {
		return tenancy.BootstrapState{}, err
	}
	_, capsJSON, _ := shared.PayloadHash(agentPayload["capabilities"])
	_, policiesJSON, _ := shared.PayloadHash(agentPayload["policies"])

	agentSeed := tenancy.DefaultAgentSeed{
		AgentID:         agentID,
		VersionID:       agentVerID,
		OrganizationID:  orgID,
		Name:            seedText.AgentName,
		Description:     seedText.AgentDescription,
		Instructions:    agentPayload["instructions"].(string),
		ModelName:       "default",
		CapabilitiesRaw: string(capsJSON),
		PoliciesRaw:     string(policiesJSON),
		PayloadHash:     agentHash,
		CreatedAt:       now,
	}

	teamMembers := []map[string]any{
		{"agent_id": agentID, "agent_version_id": agentVerID, "responsibility": "research"},
	}
	teamHash, _, err := shared.PayloadHash(map[string]any{
		"lead_agent_id": agentID,
		"members":       teamMembers,
	})
	if err != nil {
		return tenancy.BootstrapState{}, err
	}
	_, membersJSON, err := shared.PayloadHash(teamMembers)
	if err != nil {
		return tenancy.BootstrapState{}, err
	}
	teamSeed := tenancy.DefaultTeamSeed{
		TeamID:         teamID,
		VersionID:      teamVerID,
		OrganizationID: orgID,
		WorkspaceID:    wsID,
		Name:           seedText.TeamName,
		Description:    seedText.TeamDescription,
		MembersRaw:     string(membersJSON),
		LeadAgentID:    agentID,
		PayloadHash:    teamHash,
		CreatedAt:      now,
	}

	state := tenancy.BootstrapState{
		UserID:                user.ID,
		DefaultOrganizationID: orgID,
		DefaultWorkspaceID:    wsID,
		DefaultProjectID:      projID,
		DefaultTeamID:         teamID,
		DefaultAgentID:        agentID,
		BootstrappedAt:        now,
	}

	workflowSeed, err := defaultWorkflowSeed(orgID, agentID, now, locale)
	if err != nil {
		return tenancy.BootstrapState{}, err
	}

	var created bool
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		var txErr error
		created, txErr = s.tenancy.InsertBootstrapBundle(txCtx, org, member, ws, proj, agentSeed, teamSeed, workflowSeed, state)
		return txErr
	})
	if err != nil {
		return tenancy.BootstrapState{}, err
	}
	if !created {
		// Concurrent request won the PK race; re-read canonical state.
		existing, ok, err := s.tenancy.FindBootstrapState(ctx, user.ID)
		if err != nil {
			return tenancy.BootstrapState{}, err
		}
		if !ok {
			return tenancy.BootstrapState{}, fmt.Errorf("auto-provision race: bootstrap state missing after conflict")
		}
		return existing, nil
	}

	_ = s.gov.AppendAuditLog(ctx, orgID, user.ID, "tenancy.auto_provisioned", "organization", orgID, "success", tenancy.RequestIDFromContext(ctx), map[string]any{
		"workspace_id":         wsID,
		"project_id":           projID,
		"team_id":              teamID,
		"agent_id":             agentID,
		"workflow_template_id": workflowSeed.TemplateID,
	})

	return state, nil
}

// defaultWorkflowSeed builds the zero-config Research flow provisioned with every new organization.
// Stages are pinned to the default agent so Orchestrator can resolve a covering team without extra
// configuration; the final stage is a Human Gate so the approval path is exercised on first use.
func defaultWorkflowSeed(orgID, agentID string, now time.Time, locale string) (tenancy.DefaultWorkflowSeed, error) {
	seedText := localization.SeedTextFor(locale)
	stages := []domwf.StageSpec{
		{Name: "planning", Required: true, AgentID: agentID, StageRole: domwf.RolePlanning},
		{Name: "research", Required: true, AgentID: agentID, StageRole: domwf.RoleResearch},
		{Name: "report", Required: true, AgentID: agentID, StageRole: domwf.RoleReport},
		{Name: "human_approval", Required: true, RequiresApproval: true, StageRole: domwf.RoleReview},
	}
	payloadHash, stagesJSON, err := shared.PayloadHash(stages)
	if err != nil {
		return tenancy.DefaultWorkflowSeed{}, err
	}
	return tenancy.DefaultWorkflowSeed{
		TemplateID:     shared.NewID(shared.PrefixWorkflow),
		VersionID:      shared.NewID(shared.PrefixWorkflowVer),
		OrganizationID: orgID,
		SeedKey:        localization.SeedKeyDefaultWorkflow,
		KnownNames:     localization.DefaultWorkflowKnownNames(),
		Name:           seedText.WorkflowName,
		Description:    seedText.WorkflowDescription,
		StagesRaw:      string(stagesJSON),
		PayloadHash:    payloadHash,
		CreatedAt:      now,
	}, nil
}

// GetPreferences returns the authenticated user's locale, timezone, and appearance preferences.
func (s *Service) GetPreferences(ctx context.Context, userID string) (UserPreferences, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return UserPreferences{}, err
	}
	return UserPreferences{
		Locale:     tenancy.ResolveLocale(user.Locale),
		Timezone:   tenancy.ResolveTimezone(user.Timezone),
		Appearance: tenancy.ResolveAppearance(user.Appearance),
	}, nil
}

// UpdatePreferences validates and persists the authenticated user's locale/timezone/appearance preferences.
// At least one field must be provided; omitted fields keep their current value.
func (s *Service) UpdatePreferences(ctx context.Context, userID string, rawLocale, rawTimezone, rawAppearance *string) (UserPreferences, error) {
	if rawLocale == nil && rawTimezone == nil && rawAppearance == nil {
		return UserPreferences{}, fmt.Errorf("%w: locale, timezone, or appearance is required", shared.ErrInvalidArgument)
	}
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return UserPreferences{}, err
	}
	locale := tenancy.ResolveLocale(user.Locale)
	if rawLocale != nil {
		locale, err = tenancy.NormalizeLocale(*rawLocale)
		if err != nil {
			return UserPreferences{}, err
		}
	}
	timezone := tenancy.ResolveTimezone(user.Timezone)
	if rawTimezone != nil {
		timezone, err = tenancy.NormalizeTimezone(*rawTimezone)
		if err != nil {
			return UserPreferences{}, err
		}
	}
	appearance := tenancy.ResolveAppearance(user.Appearance)
	if rawAppearance != nil {
		appearance, err = tenancy.NormalizeAppearance(*rawAppearance)
		if err != nil {
			return UserPreferences{}, err
		}
	}
	if err := s.users.UpdatePreferences(ctx, userID, locale, timezone, appearance, s.clock.NowUTC()); err != nil {
		return UserPreferences{}, err
	}
	return UserPreferences{Locale: locale, Timezone: timezone, Appearance: appearance}, nil
}
