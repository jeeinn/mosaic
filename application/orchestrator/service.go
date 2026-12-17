package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	appgov "mosaic/application/governance"
	"mosaic/application/ports"
	domagt "mosaic/domain/agent"
	domgov "mosaic/domain/governance"
	dommsn "mosaic/domain/mission"
	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
	domtm "mosaic/domain/team"
	"mosaic/domain/tenancy"
	domvcs "mosaic/domain/vcs"
	domwf "mosaic/domain/workflow"
)

type CreateTeamInput struct {
	WorkspaceID string
	Name        string
	Description string
	SeedKey     string
	LeadAgentID string
	Members     []domtm.MemberSpec
}

type UpdateTeamInput struct {
	Name        string
	Description string
	LeadAgentID string
	Members     []domtm.MemberSpec
}

type CreateWorkflowInput struct {
	Name        string
	Description string
	SeedKey     string
	Stages      []domwf.StageSpec
}

type UpdateWorkflowInput struct {
	Name        string
	Description string
	Stages      []domwf.StageSpec
}

type SubmitTeamMissionInput struct {
	ProjectID            string
	TeamID               string
	WorkflowTemplateID   string
	Goal                 string
	ModelProviderID      string
	EntrySource          string // wizard | preset (default wizard)
	SceneType            string // research|content|development|custom
	ExecuteNow           bool   // false → ready mission only; true → create run + start workflow
	CandidatePlan        *domwf.MissionPlan
	PolicyOverride       domagt.Policies
	ContextRefs          []dommsn.ContextRef
	DerivedFromMissionID string
}

type SubmitTeamMissionResult struct {
	Mission    dommsn.Mission     `json:"mission"`
	MissionRun *dommsn.MissionRun `json:"mission_run,omitempty"`
	WorkflowID string             `json:"workflow_id,omitempty"`
}

// MissionListItem is the list DTO with project/workflow labels for the UI.
type MissionListItem struct {
	ID                 string `json:"id"`
	ProjectID          string `json:"project_id"`
	ProjectName        string `json:"project_name,omitempty"`
	WorkflowTemplateID string `json:"workflow_template_id,omitempty"`
	WorkflowName       string `json:"workflow_name,omitempty"`
	TeamID             string `json:"team_id,omitempty"`
	Title              string `json:"title"`
	Goal               string `json:"goal"`
	Status             string `json:"status"`
	CreatedAt          any    `json:"created_at"`
	UpdatedAt          any    `json:"updated_at"`
	LatestRunID        string `json:"latest_run_id,omitempty"`
	LatestRunStatus    string `json:"latest_run_status,omitempty"`
	CanExecute         bool   `json:"can_execute"`
}

type PlannedWorkItem struct {
	WorkItemID string   `json:"work_item_id"`
	NodeKey    string   `json:"node_key"`
	StageName  string   `json:"stage_name"`
	StageRole  string   `json:"stage_role,omitempty"`
	DependsOn  []string `json:"depends_on,omitempty"`
}

type PlanFreezeResult struct {
	Items                 []PlannedWorkItem `json:"items"`
	RequiresFinalApproval bool              `json:"requires_final_approval"`
	ApprovalStageName     string            `json:"approval_stage_name,omitempty"`
}

type Service struct {
	tx              ports.TxManager
	clock           ports.Clock
	workflows       ports.WorkflowEnginePort
	wfFactory       ports.TeamWorkflowFactory
	providerBuilder ports.ModelProviderBuilder
	toolBuilder     ports.ToolSetBuilder
	runtime         domrt.AgentRuntime
	cipher          domgov.SecretCipher

	teams       domtm.TeamRepository
	wfTemplates domwf.WorkflowRepository
	tenancy     tenancy.TenancyRepository
	agents      domagt.AgentRepository
	providers   domagt.ModelProviderRepository
	secrets     domgov.SecretRepository
	usage       domagt.UsageRepository
	missions    dommsn.MissionRepository
	artifacts   dommsn.ArtifactRepository
	context     dommsn.ContextStore
	evidence    domgov.EvidenceRepository
	approvals   dommsn.ApprovalRepository
	leases      dommsn.LeaseRepository
	sideEffects dommsn.SideEffectRepository
	storage     domrt.ArtifactStorage
	repo        domvcs.RepoProvider
	reclaimer   domvcs.CloneReclaimer
	webhooks    domgov.WebhookSender
	jobs        ports.JobDispatcher
	cloneGCJob  ports.CloneGCJobFactory
	gov         *appgov.Service
}

func NewService(
	tx ports.TxManager,
	clock ports.Clock,
	wfEngine ports.WorkflowEnginePort,
	wfFactory ports.TeamWorkflowFactory,
	providerBuilder ports.ModelProviderBuilder,
	toolBuilder ports.ToolSetBuilder,
	rt domrt.AgentRuntime,
	cipher domgov.SecretCipher,
	teamRepo domtm.TeamRepository,
	wfRepo domwf.WorkflowRepository,
	agentRepo domagt.AgentRepository,
	providerRepo domagt.ModelProviderRepository,
	secretRepo domgov.SecretRepository,
	usageRepo domagt.UsageRepository,
	missionRepo dommsn.MissionRepository,
	artifactRepo dommsn.ArtifactRepository,
	evidenceRepo domgov.EvidenceRepository,
	gov *appgov.Service,
) *Service {
	return &Service{
		tx:              tx,
		clock:           clock,
		workflows:       wfEngine,
		wfFactory:       wfFactory,
		providerBuilder: providerBuilder,
		toolBuilder:     toolBuilder,
		runtime:         rt,
		cipher:          cipher,
		teams:           teamRepo,
		wfTemplates:     wfRepo,
		agents:          agentRepo,
		providers:       providerRepo,
		secrets:         secretRepo,
		usage:           usageRepo,
		missions:        missionRepo,
		artifacts:       artifactRepo,
		evidence:        evidenceRepo,
		gov:             gov,
	}
}

// --- Team & WorkflowTemplate Management ---

func (s *Service) CreateTeam(ctx context.Context, tc tenancy.TenantContext, in CreateTeamInput) (domtm.Team, error) {
	if !tc.Role.CanWriteResources() {
		return domtm.Team{}, shared.ErrForbidden
	}
	if strings.TrimSpace(in.WorkspaceID) == "" || strings.TrimSpace(in.Name) == "" || len(in.Members) == 0 {
		return domtm.Team{}, fmt.Errorf("%w: workspace_id, name, and at least 1 member are required", shared.ErrInvalidArgument)
	}
	resolved, err := s.resolveTeamMembers(ctx, tc, in.Members)
	if err != nil {
		return domtm.Team{}, err
	}
	leadID, err := pickLead(in.LeadAgentID, resolved)
	if err != nil {
		return domtm.Team{}, err
	}
	membersJSON, err := encodeJSONField(resolved)
	if err != nil {
		return domtm.Team{}, err
	}
	now := s.clock.NowUTC()
	tm := domtm.Team{
		ID:             shared.NewID(shared.PrefixTeam),
		OrganizationID: tc.OrganizationID,
		WorkspaceID:    strings.TrimSpace(in.WorkspaceID),
		Name:           strings.TrimSpace(in.Name),
		Description:    strings.TrimSpace(in.Description),
		MembersJSON:    membersJSON,
		LeadAgentID:    leadID,
		SeedKey:        strings.TrimSpace(in.SeedKey),
		Status:         domtm.StatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.teams.Create(txCtx, tc, tm)
	})
	if err != nil {
		return domtm.Team{}, err
	}
	return tm, nil
}

func (s *Service) resolveTeamMembers(ctx context.Context, tc tenancy.TenantContext, in []domtm.MemberSpec) ([]domtm.MemberSpec, error) {
	resolved := make([]domtm.MemberSpec, 0, len(in))
	for _, m := range in {
		agt, err := s.agents.FindByID(ctx, tc, m.AgentID)
		if err != nil {
			return nil, err
		}
		enabled := m.Enabled
		if !enabled && strings.TrimSpace(m.Responsibility) != "" {
			enabled = true
		}
		resolved = append(resolved, domtm.MemberSpec{
			AgentID:        agt.ID,
			Responsibility: strings.TrimSpace(strings.ToLower(m.Responsibility)),
			Enabled:        enabled,
		})
	}
	return resolved, nil
}

// UpdateTeam updates the live Team row in place; running pipelines use the latest Team on the next node.
func (s *Service) UpdateTeam(ctx context.Context, tc tenancy.TenantContext, teamID string, in UpdateTeamInput) (domtm.Team, error) {
	if !tc.Role.CanWriteResources() {
		return domtm.Team{}, shared.ErrForbidden
	}
	existing, err := s.teams.FindByID(ctx, tc, teamID)
	if err != nil {
		return domtm.Team{}, err
	}
	if len(in.Members) == 0 {
		return domtm.Team{}, fmt.Errorf("%w: at least 1 member is required", shared.ErrInvalidArgument)
	}
	resolved, err := s.resolveTeamMembers(ctx, tc, in.Members)
	if err != nil {
		return domtm.Team{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = existing.Name
	}
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		desc = existing.Description
	}
	leadID, err := pickLead(in.LeadAgentID, resolved)
	if err != nil {
		return domtm.Team{}, err
	}
	membersJSON, err := encodeJSONField(resolved)
	if err != nil {
		return domtm.Team{}, err
	}
	existing.Name = name
	existing.Description = desc
	existing.MembersJSON = membersJSON
	existing.LeadAgentID = leadID
	existing.UpdatedAt = s.clock.NowUTC()
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.teams.Update(txCtx, tc, existing)
	})
	if err != nil {
		return domtm.Team{}, err
	}
	return existing, nil
}

func (s *Service) ListTeams(ctx context.Context, tc tenancy.TenantContext) ([]domtm.Team, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.teams.List(ctx, tc)
}

func (s *Service) ArchiveTeam(ctx context.Context, tc tenancy.TenantContext, teamID string) (domtm.Team, error) {
	if !tc.Role.CanWriteResources() {
		return domtm.Team{}, shared.ErrForbidden
	}
	if err := s.teams.SetStatus(ctx, tc, teamID, domtm.StatusArchived, s.clock.NowUTC()); err != nil {
		return domtm.Team{}, err
	}
	return s.teams.FindByID(ctx, tc, teamID)
}

func (s *Service) ArchiveWorkflowTemplate(ctx context.Context, tc tenancy.TenantContext, templateID string) (domwf.Template, error) {
	if !tc.Role.CanWriteResources() {
		return domwf.Template{}, shared.ErrForbidden
	}
	if err := s.wfTemplates.SetStatus(ctx, tc, templateID, domwf.StatusArchived, s.clock.NowUTC()); err != nil {
		return domwf.Template{}, err
	}
	return s.wfTemplates.FindByID(ctx, tc, templateID)
}

func normalizeStages(stages []domwf.StageSpec) ([]domwf.StageSpec, error) {
	if len(stages) == 0 {
		return nil, fmt.Errorf("%w: at least 1 stage is required", shared.ErrInvalidArgument)
	}
	out := make([]domwf.StageSpec, 0, len(stages))
	for _, st := range stages {
		name := strings.TrimSpace(st.Name)
		if name == "" {
			return nil, fmt.Errorf("%w: stage name cannot be empty", shared.ErrInvalidArgument)
		}
		role := strings.ToLower(strings.TrimSpace(st.StageRole))
		if !domwf.IsValidStageRole(role) {
			return nil, fmt.Errorf("%w: unsupported stage_role %q", shared.ErrInvalidArgument, st.StageRole)
		}
		if role == "" {
			role = domwf.ResolveStageRole("", name)
		}
		deps := make([]string, 0, len(st.DependsOn))
		seenDep := map[string]bool{}
		for _, dep := range st.DependsOn {
			dep = strings.TrimSpace(dep)
			if dep == "" || seenDep[strings.ToLower(dep)] {
				continue
			}
			if strings.EqualFold(dep, name) {
				return nil, fmt.Errorf("%w: stage %q cannot depend on itself", shared.ErrInvalidArgument, name)
			}
			seenDep[strings.ToLower(dep)] = true
			deps = append(deps, dep)
		}
		requiresApproval := st.RequiresApproval || domwf.IsApprovalStage(st)
		kind := strings.ToLower(strings.TrimSpace(st.ExecutorKind))
		agentID := strings.TrimSpace(st.AgentID)
		teamID := strings.TrimSpace(st.TeamID)
		if requiresApproval {
			kind, agentID, teamID = "", "", ""
		} else if kind == domwf.ExecutorTeam || (kind == "" && teamID != "") {
			kind = domwf.ExecutorTeam
			agentID = ""
			if teamID == "" {
				return nil, fmt.Errorf("%w: stage %q must bind an existing team", shared.ErrInvalidArgument, name)
			}
		} else {
			kind = domwf.ExecutorAgent
			teamID = ""
			if agentID == "" {
				return nil, fmt.Errorf("%w: stage %q must bind an existing agent", shared.ErrInvalidArgument, name)
			}
		}
		var env *domwf.StageEnv
		if !requiresApproval && st.Env != nil {
			copied := *st.Env
			if copied.Sandbox {
				copied.CloneRepo = true
			}
			env = &copied
		}
		out = append(out, domwf.StageSpec{
			Name:             name,
			Required:         st.Required,
			RequiresApproval: requiresApproval,
			ExecutorKind:     kind,
			AgentID:          agentID,
			TeamID:           teamID,
			StageRole:        role,
			Env:              env,
			DependsOn:        deps,
			PauseAfter:       st.PauseAfter && !requiresApproval,
		})
	}
	if err := validateStageGraph(out); err != nil {
		return nil, err
	}
	return out, nil
}

// validateStageGraph rejects stage layouts the runner cannot honor, so bad templates fail at
// save/update time with a readable message instead of blocking mission submission later.
// The runner executes one final human approval gate after all DAG work items finish and only
// resolves depends_on against executable (non-approval) stages.
func validateStageGraph(stages []domwf.StageSpec) error {
	approvalCount := 0
	approvalIdx := -1
	for i, st := range stages {
		if domwf.IsApprovalStage(st) {
			approvalCount++
			approvalIdx = i
		}
	}
	if approvalCount > 1 {
		return shared.NewMessageError(shared.ErrInvalidArgument, "error.workflow_multiple_approval_stages", approvalCount)
	}
	if approvalCount == 1 && approvalIdx != len(stages)-1 {
		return shared.NewMessageError(shared.ErrInvalidArgument, "error.workflow_approval_must_be_last")
	}
	indexByName := make(map[string]int, len(stages))
	for i, st := range stages {
		key := strings.ToLower(strings.TrimSpace(st.Name))
		if _, dup := indexByName[key]; dup {
			return shared.NewMessageError(shared.ErrInvalidArgument, "error.workflow_duplicate_stage_name", st.Name)
		}
		indexByName[key] = i
	}
	for _, st := range stages {
		if domwf.IsApprovalStage(st) {
			continue
		}
		for _, dep := range st.DependsOn {
			depKey := strings.ToLower(strings.TrimSpace(dep))
			if depKey == "" {
				continue
			}
			targetIdx, ok := indexByName[depKey]
			if !ok {
				return shared.NewMessageError(shared.ErrInvalidArgument, "error.workflow_unknown_dependency", st.Name, dep)
			}
			if domwf.IsApprovalStage(stages[targetIdx]) {
				return shared.NewMessageError(shared.ErrInvalidArgument, "error.workflow_depends_on_approval", st.Name, stages[targetIdx].Name)
			}
		}
	}
	return nil
}

func (s *Service) validateStageAgents(ctx context.Context, tc tenancy.TenantContext, stages []domwf.StageSpec) error {
	for _, st := range stages {
		if domwf.IsApprovalStage(st) {
			continue
		}
		if st.ExecutorKind == domwf.ExecutorTeam {
			tm, err := s.teams.FindByID(ctx, tc, st.TeamID)
			if err != nil {
				return fmt.Errorf("%w: stage %q team %s not found", shared.ErrInvalidArgument, st.Name, st.TeamID)
			}
			if tm.Status == domtm.StatusArchived || strings.TrimSpace(tm.LeadAgentID) == "" {
				return fmt.Errorf("%w: stage %q team %s is not usable", shared.ErrInvalidArgument, st.Name, st.TeamID)
			}
			continue
		}
		agt, err := s.agents.FindByID(ctx, tc, st.AgentID)
		if err != nil {
			return fmt.Errorf("%w: stage %q agent %s not found", shared.ErrInvalidArgument, st.Name, st.AgentID)
		}
		if agt.Status == domagt.StatusArchived {
			return fmt.Errorf("%w: stage %q agent %s is not usable", shared.ErrInvalidArgument, st.Name, st.AgentID)
		}
	}
	return nil
}

func (s *Service) CreateWorkflowTemplate(ctx context.Context, tc tenancy.TenantContext, in CreateWorkflowInput) (domwf.Template, error) {
	if !tc.Role.CanWriteResources() {
		return domwf.Template{}, shared.ErrForbidden
	}
	if strings.TrimSpace(in.Name) == "" {
		return domwf.Template{}, fmt.Errorf("%w: workflow name is required", shared.ErrInvalidArgument)
	}
	stages, err := normalizeStages(in.Stages)
	if err != nil {
		return domwf.Template{}, err
	}
	if err := s.validateStageAgents(ctx, tc, stages); err != nil {
		return domwf.Template{}, err
	}
	stagesJSON, err := encodeJSONField(stages)
	if err != nil {
		return domwf.Template{}, err
	}
	now := s.clock.NowUTC()
	tpl := domwf.Template{
		ID:             shared.NewID(shared.PrefixWorkflow),
		OrganizationID: tc.OrganizationID,
		Name:           strings.TrimSpace(in.Name),
		Description:    strings.TrimSpace(in.Description),
		StagesJSON:     stagesJSON,
		SeedKey:        strings.TrimSpace(in.SeedKey),
		Status:         domwf.StatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.wfTemplates.Create(txCtx, tc, tpl)
	})
	if err != nil {
		return domwf.Template{}, err
	}
	return tpl, nil
}

// UpdateWorkflowTemplate updates the live template in place; subsequent nodes resolve the new stages/agents.
func (s *Service) UpdateWorkflowTemplate(ctx context.Context, tc tenancy.TenantContext, templateID string, in UpdateWorkflowInput) (domwf.Template, error) {
	if !tc.Role.CanWriteResources() {
		return domwf.Template{}, shared.ErrForbidden
	}
	existing, err := s.wfTemplates.FindByID(ctx, tc, templateID)
	if err != nil {
		return domwf.Template{}, err
	}
	stages, err := normalizeStages(in.Stages)
	if err != nil {
		return domwf.Template{}, err
	}
	if err := s.validateStageAgents(ctx, tc, stages); err != nil {
		return domwf.Template{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = existing.Name
	}
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		desc = existing.Description
	}
	stagesJSON, err := encodeJSONField(stages)
	if err != nil {
		return domwf.Template{}, err
	}
	existing.Name = name
	existing.Description = desc
	existing.StagesJSON = stagesJSON
	existing.UpdatedAt = s.clock.NowUTC()
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.wfTemplates.Update(txCtx, tc, existing)
	})
	if err != nil {
		return domwf.Template{}, err
	}
	return existing, nil
}

func (s *Service) ListWorkflowTemplates(ctx context.Context, tc tenancy.TenantContext) ([]domwf.Template, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.wfTemplates.List(ctx, tc)
}

// --- Multi-Agent Mission Submission & Orchestration ---

// SubmitTeamMission creates a Team-bound Mission (team_id != NULL, NO Mission.mode field)
// and launches a Laravel Go Durable Workflow via WorkflowEnginePort (ARCHITECTURE.md §5.2).
func (s *Service) SubmitTeamMission(ctx context.Context, tc tenancy.TenantContext, in SubmitTeamMissionInput) (SubmitTeamMissionResult, error) {
	if !tc.Role.CanWriteResources() {
		return SubmitTeamMissionResult{}, shared.ErrForbidden
	}
	if err := s.gov.CheckQuota(ctx, tc, ""); err != nil {
		return SubmitTeamMissionResult{}, err
	}
	goal := strings.TrimSpace(in.Goal)
	projectID := strings.TrimSpace(in.ProjectID)
	workflowID := strings.TrimSpace(in.WorkflowTemplateID)
	if goal == "" || projectID == "" || workflowID == "" {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: project_id, workflow_template_id, and goal are required", shared.ErrInvalidArgument)
	}
	if proj, err := s.tenancy.FindProject(ctx, tc, projectID); err == nil && proj.Status == tenancy.ProjectStatusArchived {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: project is archived", shared.ErrStateConflict)
	}
	tpl, err := s.wfTemplates.FindByID(ctx, tc, workflowID)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	if tpl.Status == domwf.StatusArchived {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: workflow template is archived", shared.ErrInvalidArgument)
	}
	var wfStages []domwf.StageSpec
	if err := json.Unmarshal([]byte(tpl.StagesJSON), &wfStages); err != nil {
		return SubmitTeamMissionResult{}, err
	}
	wfStages, err = normalizeStages(wfStages)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	in.ProjectID = projectID
	in.WorkflowTemplateID = workflowID

	teamID := strings.TrimSpace(in.TeamID)
	if teamID == "" {
		resolved, resolveErr := s.resolveCoveringTeam(ctx, tc, projectID, tpl.ID)
		if resolveErr != nil {
			return SubmitTeamMissionResult{}, resolveErr
		}
		teamID = resolved
	}

	var (
		tm             *domtm.Team
		defaultAgentID *string
		agentRef       string
		frozenPlan     domwf.MissionPlan
	)
	if teamID != "" {
		found, findErr := s.teams.FindByID(ctx, tc, teamID)
		if findErr != nil {
			return SubmitTeamMissionResult{}, findErr
		}
		if found.Status == domtm.StatusArchived {
			return SubmitTeamMissionResult{}, fmt.Errorf("%w: team is archived", shared.ErrInvalidArgument)
		}
		tm = &found
		in.TeamID = found.ID
		plan := in.CandidatePlan
		if plan == nil {
			auto, buildErr := s.buildPlanForTeam(ctx, tc, found.ID, tpl.ID, goal)
			if buildErr != nil {
				return SubmitTeamMissionResult{}, buildErr
			}
			plan = &auto
		}
		materialized, matErr := s.materializeTeamNodes(ctx, tc, goal, *plan)
		if matErr != nil {
			return SubmitTeamMissionResult{}, matErr
		}
		if _, err := s.validateCandidatePlan(ctx, tc, found.ID, tpl.ID, materialized); err != nil {
			return SubmitTeamMissionResult{}, fmt.Errorf("workflow agents must belong to selected team (team=%s workflow=%s): %w", found.ID, tpl.ID, err)
		}
		agentRef = found.LeadAgentID
		frozenPlan = materialized
	} else {
		members, primaryAgentID, soloErr := s.resolveSoloMembers(ctx, tc, tpl.ID)
		if soloErr != nil {
			return SubmitTeamMissionResult{}, soloErr
		}
		defaultAgentID = &primaryAgentID
		agentRef = primaryAgentID
		in.TeamID = ""
		plan := in.CandidatePlan
		if plan == nil {
			auto, buildErr := s.buildPlanForMembers(ctx, tc, tpl.ID, goal)
			if buildErr != nil {
				return SubmitTeamMissionResult{}, buildErr
			}
			plan = &auto
		}
		materialized, matErr := s.materializeTeamNodes(ctx, tc, goal, *plan)
		if matErr != nil {
			return SubmitTeamMissionResult{}, matErr
		}
		if _, err := s.validatePlanWithMembers(ctx, tc, members, tpl.ID, materialized); err != nil {
			return SubmitTeamMissionResult{}, err
		}
		frozenPlan = materialized
	}

	var providerIDPtr *string
	providerIDValue := strings.TrimSpace(in.ModelProviderID)
	if providerIDValue != "" {
		if _, err := s.providers.FindByID(ctx, tc, providerIDValue); err != nil {
			return SubmitTeamMissionResult{}, err
		}
		providerIDPtr = &providerIDValue
	}

	now := s.clock.NowUTC()
	title := goal
	if len([]rune(title)) > 60 {
		title = string([]rune(title)[:60]) + "..."
	}
	msnID := shared.NewID(shared.PrefixMission)
	runID := shared.NewID(shared.PrefixMissionRun)

	var teamIDPtr *string
	if tm != nil {
		id := tm.ID
		teamIDPtr = &id
	}
	msn := dommsn.Mission{
		ID:                 msnID,
		OrganizationID:     tc.OrganizationID,
		ProjectID:          projectID,
		TeamID:             teamIDPtr,
		DefaultAgentID:     defaultAgentID,
		WorkflowTemplateID: workflowID,
		Title:              title,
		Goal:               goal,
		Status:             dommsn.MissionReady,
		Version:            1,
		CreatedByUserID:    tc.UserID,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	entrySource := strings.TrimSpace(in.EntrySource)
	if entrySource != "preset" {
		entrySource = "wizard"
	}
	sceneType := strings.TrimSpace(in.SceneType)
	if sceneType == "" {
		sceneType = "custom"
	}
	hasTeam := tm != nil

	if !in.ExecuteNow {
		err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			if err := s.missions.CreateMission(txCtx, tc, msn); err != nil {
				return err
			}
			if _, err := s.gov.RecordEvent(txCtx, tc, "mission_intent", map[string]any{"scene_type": sceneType}); err != nil {
				return err
			}
			_, err := s.gov.RecordEvent(txCtx, tc, "mission_submit", map[string]any{
				"entry_source": entrySource, "mission_id": msn.ID, "has_team": hasTeam, "execute_now": false,
			})
			return err
		})
		if err != nil {
			return SubmitTeamMissionResult{}, err
		}
		if err := s.attachContext(ctx, tc, msn, in); err != nil {
			return SubmitTeamMissionResult{}, err
		}
		return SubmitTeamMissionResult{Mission: msn}, nil
	}

	run := dommsn.MissionRun{
		ID:                runID,
		OrganizationID:    tc.OrganizationID,
		MissionID:         msnID,
		Status:            dommsn.RunQueued,
		Version:           1,
		AgentVersionID:    agentRef,
		TeamVersionID:     teamID,
		WorkflowVersionID: workflowID,
		Goal:              goal,
		ModelProviderID:   providerIDPtr,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	runSpec, err := s.freezeRunSpec(ctx, tc, runSpecInput{
		MissionID:          msnID,
		MissionRunID:       runID,
		ProjectID:          projectID,
		Goal:               goal,
		WorkflowTemplateID: workflowID,
		Stages:             wfStages,
		Plan:               frozenPlan,
		PolicyOverride:     in.PolicyOverride,
		ModelProviderID:    providerIDValue,
		Now:                now,
	})
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.CreateTeamMissionAndRun(txCtx, tc, msn, run); err != nil {
			return err
		}
		if err := s.persistRunSpec(txCtx, tc, runSpec); err != nil {
			return err
		}
		if _, err := s.gov.RecordEvent(txCtx, tc, "mission_intent", map[string]any{"scene_type": sceneType}); err != nil {
			return err
		}
		_, err := s.gov.RecordEvent(txCtx, tc, "mission_submit", map[string]any{
			"entry_source": entrySource, "mission_id": msn.ID, "has_team": hasTeam, "execute_now": true,
		})
		return err
	})
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	if err := s.attachContext(ctx, tc, msn, in); err != nil {
		return SubmitTeamMissionResult{}, s.failQueuedRun(ctx, tc, run.ID, err)
	}
	wfID, err := s.requeueRun(ctx, tc, run.ID)
	if err != nil {
		return SubmitTeamMissionResult{}, s.failQueuedRun(ctx, tc, run.ID, fmt.Errorf("queue mission run: %w", err))
	}
	return SubmitTeamMissionResult{Mission: msn, MissionRun: &run, WorkflowID: wfID}, nil
}

// ExecuteMission starts the first MissionRun for a ready mission created with execute_now=false.
func (s *Service) ExecuteMission(ctx context.Context, tc tenancy.TenantContext, missionID string) (SubmitTeamMissionResult, error) {
	if !tc.Role.CanWriteResources() {
		return SubmitTeamMissionResult{}, shared.ErrForbidden
	}
	msn, err := s.missions.FindMission(ctx, tc, missionID)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	if msn.Status != dommsn.MissionReady && msn.Status != dommsn.MissionDraft {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: mission status %s cannot execute", shared.ErrInvalidArgument, msn.Status)
	}
	if _, err := s.missions.FindLatestRunByMission(ctx, tc, msn.ID); err == nil {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: mission already has a run", shared.ErrInvalidArgument)
	} else if !errors.Is(err, shared.ErrNotFound) {
		return SubmitTeamMissionResult{}, err
	}
	wfID := strings.TrimSpace(msn.WorkflowTemplateID)
	if wfID == "" {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: mission missing workflow_template_id", shared.ErrInvalidArgument)
	}
	tpl, err := s.wfTemplates.FindByID(ctx, tc, wfID)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	if tpl.Status == domwf.StatusArchived {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: workflow template is archived", shared.ErrInvalidArgument)
	}
	var wfStages []domwf.StageSpec
	if err := json.Unmarshal([]byte(tpl.StagesJSON), &wfStages); err != nil {
		return SubmitTeamMissionResult{}, err
	}
	wfStages, err = normalizeStages(wfStages)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	var (
		teamID   string
		agentRef string
	)
	if msn.TeamID != nil && strings.TrimSpace(*msn.TeamID) != "" {
		teamID = strings.TrimSpace(*msn.TeamID)
		tm, findErr := s.teams.FindByID(ctx, tc, teamID)
		if findErr != nil {
			return SubmitTeamMissionResult{}, findErr
		}
		if tm.Status == domtm.StatusArchived {
			return SubmitTeamMissionResult{}, fmt.Errorf("%w: team is archived", shared.ErrInvalidArgument)
		}
		agentRef = tm.LeadAgentID
	} else {
		resolvedTeam, resolveErr := s.resolveCoveringTeam(ctx, tc, msn.ProjectID, tpl.ID)
		if resolveErr != nil {
			return SubmitTeamMissionResult{}, resolveErr
		}
		if resolvedTeam != "" {
			tm, findErr := s.teams.FindByID(ctx, tc, resolvedTeam)
			if findErr != nil {
				return SubmitTeamMissionResult{}, findErr
			}
			if tm.Status == domtm.StatusArchived {
				return SubmitTeamMissionResult{}, fmt.Errorf("%w: team is archived", shared.ErrInvalidArgument)
			}
			teamID = tm.ID
			agentRef = tm.LeadAgentID
		} else {
			members, _, soloErr := s.resolveSoloMembers(ctx, tc, tpl.ID)
			if soloErr != nil {
				return SubmitTeamMissionResult{}, soloErr
			}
			agentRef = members[0].AgentID
			if msn.DefaultAgentID == nil {
				id := members[0].AgentID
				msn.DefaultAgentID = &id
			}
		}
	}
	plan, planErr := buildDefaultDAGPlan(msn.Goal, wfStages)
	if planErr != nil {
		return SubmitTeamMissionResult{}, planErr
	}
	plan, planErr = s.materializeTeamNodes(ctx, tc, msn.Goal, plan)
	if planErr != nil {
		return SubmitTeamMissionResult{}, planErr
	}
	if msn.Status == dommsn.MissionDraft {
		if err := s.missions.TransitionMissionStatus(ctx, tc, msn.ID, dommsn.MissionDraft, dommsn.MissionReady, s.clock.NowUTC()); err != nil {
			return SubmitTeamMissionResult{}, err
		}
		msn.Status = dommsn.MissionReady
	}
	now := s.clock.NowUTC()
	run := dommsn.MissionRun{
		ID:                shared.NewID(shared.PrefixMissionRun),
		OrganizationID:    tc.OrganizationID,
		MissionID:         msn.ID,
		Status:            dommsn.RunQueued,
		Version:           1,
		AgentVersionID:    agentRef,
		TeamVersionID:     teamID,
		WorkflowVersionID: tpl.ID,
		Goal:              msn.Goal,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	runSpec, specErr := s.freezeRunSpec(ctx, tc, runSpecInput{
		MissionID:          msn.ID,
		MissionRunID:       run.ID,
		ProjectID:          msn.ProjectID,
		Goal:               msn.Goal,
		WorkflowTemplateID: msn.WorkflowTemplateID,
		Stages:             wfStages,
		Plan:               plan,
		Now:                now,
	})
	if specErr != nil {
		return SubmitTeamMissionResult{}, specErr
	}
	if err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.CreateRun(txCtx, tc, run); err != nil {
			return err
		}
		return s.persistRunSpec(txCtx, tc, runSpec)
	}); err != nil {
		return SubmitTeamMissionResult{}, err
	}
	queuedID, err := s.requeueRun(ctx, tc, run.ID)
	if err != nil {
		return SubmitTeamMissionResult{}, s.failQueuedRun(ctx, tc, run.ID, fmt.Errorf("queue mission run: %w", err))
	}
	return SubmitTeamMissionResult{Mission: msn, MissionRun: &run, WorkflowID: queuedID}, nil
}

type MissionListPage struct {
	Items    []MissionListItem `json:"items"`
	Total    int               `json:"total"`
	Page     int               `json:"page"`
	PageSize int               `json:"page_size"`
}

// failQueuedRun records that the durable workflow never started. The run would
// otherwise stay queued with nothing to advance it (P2-3).
func (s *Service) failQueuedRun(ctx context.Context, tc tenancy.TenantContext, runID string, cause error) error {
	if cause == nil {
		return nil
	}
	if err := s.missions.TransitionRunStatus(ctx, tc, runID, dommsn.RunQueued, dommsn.RunFailed, cause.Error(), s.clock.NowUTC()); err != nil {
		return fmt.Errorf("%w (mark run failed: %v)", cause, err)
	}
	return cause
}

func (s *Service) ListMissions(ctx context.Context, tc tenancy.TenantContext, page, pageSize int, statusFilter, query, projectID string) (MissionListPage, error) {
	if !tc.Role.CanRead() {
		return MissionListPage{}, shared.ErrForbidden
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}
	items, total, err := s.missions.ListMissionsPage(ctx, tc, dommsn.ListMissionsFilter{
		Query:     query,
		Status:    statusFilter,
		ProjectID: strings.TrimSpace(projectID),
		Limit:     pageSize,
		Offset:    (page - 1) * pageSize,
	})
	if err != nil {
		return MissionListPage{}, err
	}
	out := make([]MissionListItem, 0, len(items))
	for _, m := range items {
		row := MissionListItem{
			ID:                 m.ID,
			ProjectID:          m.ProjectID,
			WorkflowTemplateID: m.WorkflowTemplateID,
			Title:              m.Title,
			Goal:               m.Goal,
			Status:             string(m.Status),
			CreatedAt:          m.CreatedAt,
			UpdatedAt:          m.UpdatedAt,
			CanExecute:         m.Status == dommsn.MissionReady || m.Status == dommsn.MissionDraft,
		}
		if m.TeamID != nil {
			row.TeamID = *m.TeamID
		}
		if s.tenancy != nil && m.ProjectID != "" {
			if p, err := s.tenancy.FindProject(ctx, tc, m.ProjectID); err == nil {
				row.ProjectName = p.Name
			}
		}
		if m.WorkflowTemplateID != "" {
			if tpl, err := s.wfTemplates.FindByID(ctx, tc, m.WorkflowTemplateID); err == nil {
				row.WorkflowName = tpl.Name
			}
		}
		if run, err := s.missions.FindLatestRunByMission(ctx, tc, m.ID); err == nil {
			row.LatestRunID = run.ID
			row.LatestRunStatus = string(run.Status)
			row.CanExecute = false
			if row.WorkflowName == "" && run.WorkflowVersionID != "" {
				if tpl, err := s.wfTemplates.FindByID(ctx, tc, run.WorkflowVersionID); err == nil {
					row.WorkflowTemplateID = tpl.ID
					row.WorkflowName = tpl.Name
				}
			}
		}
		out = append(out, row)
	}
	return MissionListPage{Items: out, Total: total, Page: page, PageSize: pageSize}, nil
}

// UpdateMissionProject reassigns a mission to another project (V1.6 backfill, DOMAIN-MODEL §4.1a).
// Context refs and derived_from links pin the mission to its current project; artifacts follow in
// the same transaction so deliverables stay filed consistently.
func (s *Service) UpdateMissionProject(ctx context.Context, tc tenancy.TenantContext, missionID, projectID string) (dommsn.Mission, error) {
	if !tc.Role.CanWriteResources() {
		return dommsn.Mission{}, shared.ErrForbidden
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return dommsn.Mission{}, fmt.Errorf("%w: project_id is required", shared.ErrInvalidArgument)
	}
	if _, err := s.tenancy.FindProject(ctx, tc, projectID); err != nil {
		return dommsn.Mission{}, err
	}
	msn, err := s.missions.FindMission(ctx, tc, missionID)
	if err != nil {
		return dommsn.Mission{}, err
	}
	if msn.ProjectID == projectID {
		return msn, nil
	}
	if s.context != nil {
		refs, err := s.context.ListRefs(ctx, tc, missionID)
		if err != nil {
			return dommsn.Mission{}, err
		}
		if len(refs) > 0 {
			return dommsn.Mission{}, fmt.Errorf("%w: remove context references before moving the mission", shared.ErrInvalidArgument)
		}
		rel, err := s.context.HasAnyRelation(ctx, tc, missionID)
		if err != nil {
			return dommsn.Mission{}, err
		}
		if rel {
			return dommsn.Mission{}, fmt.Errorf("%w: missions linked by derived_from must stay in the same project", shared.ErrInvalidArgument)
		}
	}
	now := s.clock.NowUTC()
	if err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.UpdateProject(txCtx, tc, missionID, projectID, now); err != nil {
			return err
		}
		return s.artifacts.UpdateProjectByMission(txCtx, tc, missionID, projectID)
	}); err != nil {
		return dommsn.Mission{}, err
	}
	msn.ProjectID = projectID
	msn.UpdatedAt = now
	return msn, nil
}

// PlanAndFreeze is Durable Workflow Step 1: validates the frozen plan, freezes
// the RunSnapshot + genesis evidence_ledger node, and persists DAG WorkItems.
func (s *Service) PlanAndFreeze(ctx context.Context, tc tenancy.TenantContext, runID string) (PlanFreezeResult, error) {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return PlanFreezeResult{}, err
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return PlanFreezeResult{}, err
	}
	spec, hasSpec, specErr := s.findRunSpec(ctx, tc, runID)
	if specErr != nil {
		return PlanFreezeResult{}, specErr
	}
	var (
		wfTemplateID string
		stages       []domwf.StageSpec
		plan         domwf.MissionPlan
	)
	if hasSpec {
		wfTemplateID = spec.WorkflowTemplateID
		stages = spec.Stages
		plan = spec.Plan
	} else {
		wfTemplateID = run.WorkflowVersionID
		if strings.TrimSpace(wfTemplateID) == "" {
			wfTemplateID = msn.WorkflowTemplateID
		}
		tpl, tplErr := s.wfTemplates.FindByID(ctx, tc, wfTemplateID)
		if tplErr != nil {
			return PlanFreezeResult{}, tplErr
		}
		if err := json.Unmarshal([]byte(tpl.StagesJSON), &stages); err != nil {
			return PlanFreezeResult{}, err
		}
		plan, err = buildDefaultDAGPlan(msn.Goal, stages)
		if err != nil {
			return PlanFreezeResult{}, err
		}
		plan, err = s.materializeTeamNodes(ctx, tc, msn.Goal, plan)
		if err != nil {
			return PlanFreezeResult{}, err
		}
	}
	teamID := strings.TrimSpace(run.TeamVersionID)
	if teamID == "" && msn.TeamID != nil {
		teamID = strings.TrimSpace(*msn.TeamID)
	}

	now := s.clock.NowUTC()
	if err := s.copyContextIntoRun(ctx, tc, msn, &run, now); err != nil {
		return PlanFreezeResult{}, err
	}
	if err := s.missions.TransitionMissionStatus(ctx, tc, msn.ID, dommsn.MissionReady, dommsn.MissionRunning, now); err != nil {
		return PlanFreezeResult{}, err
	}
	if err := s.missions.TransitionRunStatus(ctx, tc, run.ID, dommsn.RunQueued, dommsn.RunPlanning, "", now); err != nil {
		return PlanFreezeResult{}, err
	}

	requiresApproval := false
	approvalStage := ""
	for _, st := range stages {
		if domwf.IsApprovalStage(st) {
			requiresApproval = true
			approvalStage = st.Name
		}
	}
	orderedNodes, err := s.validatePlanWithFrozenSpec(nil, stages, plan)
	if err != nil {
		_ = s.missions.TransitionRunStatus(ctx, tc, run.ID, dommsn.RunPlanning, dommsn.RunFailed, err.Error(), s.clock.NowUTC())
		_ = s.missions.TransitionMissionStatus(ctx, tc, msn.ID, dommsn.MissionRunning, dommsn.MissionFailed, s.clock.NowUTC())
		return PlanFreezeResult{}, err
	}

	agentIDs := make([]string, 0, len(orderedNodes))
	seenAgent := map[string]bool{}
	addAgent := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seenAgent[id] {
			return
		}
		seenAgent[id] = true
		agentIDs = append(agentIDs, id)
	}
	for _, node := range orderedNodes {
		addAgent(node.AgentID)
		if strings.TrimSpace(node.TeamID) == "" {
			continue
		}
		// A team node executes through the team lead plus its enabled roster; snapshot every
		// member so the run detail reflects the agents that actually take part.
		tm, teamErr := s.teams.FindByID(ctx, tc, node.TeamID)
		if teamErr != nil {
			continue
		}
		addAgent(tm.LeadAgentID)
		var members []domtm.MemberSpec
		if json.Unmarshal([]byte(tm.MembersJSON), &members) == nil {
			for _, m := range members {
				if memberActive(m) {
					addAgent(m.AgentID)
				}
			}
		}
	}
	workItems := make([]dommsn.WorkItem, 0, len(orderedNodes))
	planned := make([]PlannedWorkItem, 0, len(orderedNodes))
	for _, node := range orderedNodes {
		deps := node.DependsOn
		if deps == nil {
			deps = []string{}
		}
		_, depJSON, _ := shared.PayloadHash(deps)
		st := dommsn.WorkItemPending
		if len(deps) == 0 {
			st = dommsn.WorkItemReady
		}
		wi := dommsn.WorkItem{
			ID:             shared.NewID(shared.PrefixWorkItem),
			OrganizationID: tc.OrganizationID,
			MissionRunID:   run.ID,
			NodeKey:        node.Key,
			StageName:      node.Stage,
			StageRole:      node.Role,
			Title:          node.Title,
			Description:    node.Description,
			AgentID:        node.AgentID,
			AgentVersionID: node.AgentID,
			Step:           workItemStep(node),
			DependsOnJSON:  string(depJSON),
			TeamVersionID:  node.TeamID,
			PauseAfter:     node.PauseAfter,
			Round:          1,
			Status:         st,
			Version:        1,
			Priority:       node.Priority,
			CreatedAt:      now,
			UpdatedAt:      now,
		}
		workItems = append(workItems, wi)
		planned = append(planned, PlannedWorkItem{
			WorkItemID: wi.ID,
			NodeKey:    wi.NodeKey,
			StageName:  wi.StageName,
			StageRole:  wi.StageRole,
			DependsOn:  deps,
		})
	}

	manifestHash, err := s.freezeManifest(ctx, tc, msn, run.ID, now)
	if err != nil {
		_ = s.missions.TransitionRunStatus(ctx, tc, run.ID, dommsn.RunPlanning, dommsn.RunFailed, err.Error(), s.clock.NowUTC())
		_ = s.missions.TransitionMissionStatus(ctx, tc, msn.ID, dommsn.MissionRunning, dommsn.MissionFailed, s.clock.NowUTC())
		return PlanFreezeResult{}, err
	}
	_, agentIDsJSON, _ := shared.PayloadHash(agentIDs)
	_, planJSON, _ := shared.PayloadHash(orderedNodes)
	wfHash, _, _ := shared.PayloadHash(stages)
	cfgWorkflowID := wfTemplateID
	cfgTeamID := teamID
	configSnapPayload := domgov.ConfigSnapshotV1(cfgWorkflowID, wfHash, cfgTeamID, "", agentIDs, orderedNodes, manifestHash)
	configHash, configCanonical, err := shared.PayloadHash(configSnapPayload)
	if err != nil {
		return PlanFreezeResult{}, err
	}
	snap := domgov.RunSnapshot{
		ID:                  shared.NewID(shared.PrefixRunSnapshot),
		OrganizationID:      tc.OrganizationID,
		MissionRunID:        run.ID,
		WorkflowVersionID:   cfgWorkflowID,
		TeamVersionID:       cfgTeamID,
		AgentVersionIDsJSON: string(agentIDsJSON),
		PlanSnapshotJSON:    string(planJSON),
		ConfigSnapshotHash:  configHash,
		CreatedAt:           now,
	}
	genesis := domgov.EvidenceEntry{
		ID:             shared.NewID(shared.PrefixEvidence),
		OrganizationID: tc.OrganizationID,
		MissionRunID:   run.ID,
		Seq:            0,
		RecordType:     domgov.EvidenceConfigSnapshot,
		RecordID:       snap.ID,
		PayloadJSON:    string(configCanonical),
		PayloadHash:    configHash,
		PrevChainHash:  shared.GenesisPrevHash,
		ChainHash:      shared.ChainHash(shared.GenesisPrevHash, configHash),
		CreatedAt:      now,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.evidence.CreateRunSnapshot(txCtx, tc, snap); err != nil {
			return err
		}
		if err := s.evidence.AppendEvidence(txCtx, tc, genesis); err != nil {
			return err
		}
		if err := s.missions.CreateWorkItems(txCtx, tc, workItems); err != nil {
			return err
		}
		return s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunPlanning, dommsn.RunRunning, "", now)
	})
	if err != nil {
		return PlanFreezeResult{}, err
	}
	return PlanFreezeResult{
		Items:                 planned,
		RequiresFinalApproval: requiresApproval,
		ApprovalStageName:     approvalStage,
	}, nil
}

// ExecuteWorkItemStep runs a single DAG WorkItem after verifying all upstream dependencies succeeded,
// passes upstream outputs as context, seals Execution, appends evidence_ledger, and unlocks downstream WorkItems.
func (s *Service) ExecuteWorkItemStep(ctx context.Context, tc tenancy.TenantContext, runID, workItemID string) (bool, error) {
	var pause bool
	err := s.runWorkItem(ctx, tc, runID, workItemID, &pause)
	return pause, err
}

func (s *Service) runWorkItem(ctx context.Context, tc tenancy.TenantContext, runID, workItemID string, pauseOut *bool) error {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return err
	}
	wi, err := s.missions.FindWorkItem(ctx, tc, workItemID)
	if err != nil {
		return err
	}

	// Build upstream context from completed WorkItems + their sealed Executions
	allItems, err := s.missions.ListWorkItemsByRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	allExecs, err := s.missions.ListExecutionsByRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	execOutByWI := make(map[string]string, len(allExecs))
	for _, ex := range allExecs {
		if ex.Status == dommsn.ExecutionSucceeded {
			execOutByWI[ex.WorkItemID] = ex.OutputText
		}
	}

	var deps []string
	_ = json.Unmarshal([]byte(wi.DependsOnJSON), &deps)
	var upstreamBuf strings.Builder
	if len(deps) > 0 {
		byKey := make(map[string]dommsn.WorkItem, len(allItems))
		for _, item := range allItems {
			byKey[item.NodeKey] = item
		}
		upstreamBuf.WriteString("\n\n### Upstream Team Outputs\n")
		for _, dk := range deps {
			up, ok := byKey[dk]
			if !ok || up.Status != dommsn.WorkItemSucceeded {
				return fmt.Errorf("orchestrator: upstream dependency %q not succeeded for work_item %s", dk, wi.ID)
			}
			upstreamBuf.WriteString(fmt.Sprintf("- [%s / %s]: %s\n", up.StageName, up.Title, execOutByWI[up.ID]))
		}
	}

	spec, hasSpec, err := s.findRunSpec(ctx, tc, runID)
	if err != nil {
		return err
	}
	frozenAgent, err := s.runWorkSpecAgent(ctx, tc, wi, spec, hasSpec)
	if err != nil {
		return err
	}
	agentVersionID := frozenAgent.AgentVersionID

	provider, modelName, err := s.resolveProvider(ctx, tc, run.ModelProviderID, frozenAgent.ModelProviderID, frozenAgent.ModelName)
	if err != nil {
		return err
	}

	if err := s.gov.CheckQuota(ctx, tc, runID); err != nil {
		return err
	}

	now := s.clock.NowUTC()
	exeID := shared.NewID(shared.PrefixExecution)
	leaseOwner := "worker:" + exeID
	if s.leases != nil {
		acquired, _, err := s.leases.AcquireOrReclaim(ctx, tc, dommsn.ExecutionLease{
			WorkItemID:     wi.ID,
			OrganizationID: tc.OrganizationID,
			MissionRunID:   run.ID,
			ExecutionID:    exeID,
			LeaseOwner:     leaseOwner,
			LeaseExpiresAt: now.Add(LeaseTTL),
		}, now)
		if err != nil {
			return err
		}
		if !acquired {
			return fmt.Errorf("%w: work_item %s is actively leased by another worker", shared.ErrStateConflict, wi.ID)
		}
		defer func() {
			_ = s.leases.Release(ctx, tc, wi.ID, leaseOwner)
		}()
	}

	if wi.Status == dommsn.WorkItemPending {
		if err := s.missions.TransitionWorkItemStatus(ctx, tc, wi.ID, dommsn.WorkItemPending, dommsn.WorkItemReady, now); err != nil {
			return err
		}
	}
	if err := s.missions.TransitionWorkItemStatus(ctx, tc, wi.ID, dommsn.WorkItemReady, dommsn.WorkItemRunning, now); err != nil {
		return err
	}
	failRunningWI := func(cause error) error {
		_ = s.missions.TransitionWorkItemStatus(ctx, tc, wi.ID, dommsn.WorkItemRunning, dommsn.WorkItemFailed, s.clock.NowUTC())
		return cause
	}

	promptText, promptErr := s.workItemPrompt(ctx, tc, msn, run, wi, upstreamBuf.String(), allItems, execOutByWI)
	if promptErr != nil {
		return failRunningWI(promptErr)
	}
	_, inputRaw, _ := shared.PayloadHash(map[string]any{"work_item_id": wi.ID, "stage": wi.StageName, "prompt": promptText})

	exe := dommsn.Execution{
		ID:             exeID,
		OrganizationID: tc.OrganizationID,
		MissionRunID:   run.ID,
		WorkItemID:     wi.ID,
		AgentVersionID: agentVersionID,
		ModelProvider:  provider.Name(),
		ModelName:      modelName,
		Status:         dommsn.ExecutionLeased,
		Version:        1,
		InputJSON:      string(inputRaw),
		ToolCallsJSON:  "[]",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.missions.CreateExecution(ctx, tc, exe); err != nil {
		return err
	}
	if err := s.missions.MarkExecutionRunning(ctx, tc, exe.ID, provider.Name(), modelName, now); err != nil {
		return err
	}

	policies := frozenAgent.Policies.WithDefaults()

	toolSet := s.toolBuilder.BuildForRun(tc.WorkspaceID, msn.ProjectID, run.ID, exe.ID, msn.Title)
	execRes, execErr := s.runtime.Execute(ctx, domrt.ExecutionInput{
		ExecutionID:  exe.ID,
		MissionRunID: run.ID,
		ProjectID:    msn.ProjectID,
		WorkspaceID:  tc.WorkspaceID,
		Tenant:       tc,
		Instructions: frozenAgent.Instructions,
		UserPrompt:   promptText,
		ModelName:    modelName,
		Policies:     policies,
		Provider:     provider,
		Tools:        toolSet,
	})

	finishedAt := s.clock.NowUTC()
	if execRes == nil {
		execRes = &domrt.ExecutionResult{ProviderName: provider.Name(), ModelName: modelName, ToolCalls: []domrt.ToolCallRecord{}}
	}
	toolCallsBytes, _ := json.Marshal(execRes.ToolCalls)
	exeStatus := dommsn.ExecutionSucceeded
	wiStatus := dommsn.WorkItemSucceeded
	errMsg := ""
	var dispatched []dispatchedItem
	if execErr != nil {
		exeStatus = dommsn.ExecutionFailed
		wiStatus = dommsn.WorkItemFailed
		errMsg = execErr.Error()
	} else if wi.Step == stepDispatch || wi.Step == stepRuling {
		var prepErr error
		dispatched, prepErr = s.prepareProtocolStep(ctx, tc, wi, execRes.OutputText, finishedAt)
		if prepErr != nil {
			exeStatus = dommsn.ExecutionFailed
			wiStatus = dommsn.WorkItemFailed
			errMsg = prepErr.Error()
			execErr = prepErr
		}
	}

	exePayload := map[string]any{
		"execution_id":     exe.ID,
		"work_item_id":     wi.ID,
		"stage":            wi.StageName,
		"agent_version_id": agentVersionID,
		"model_provider":   execRes.ProviderName,
		"model_name":       execRes.ModelName,
		"status":           string(exeStatus),
		"output_text":      execRes.OutputText,
		"tool_calls":       execRes.ToolCalls,
		"input_tokens":     execRes.InputTokens,
		"output_tokens":    execRes.OutputTokens,
		"cost_micro_usd":   execRes.CostMicroUSD,
		"error_message":    errMsg,
		"finished_at":      finishedAt.Format("2006-01-02T15:04:05.000Z"),
	}
	payloadHash, exeCanonical, _ := shared.PayloadHash(exePayload)

	sealed := dommsn.Execution{
		ID:             exe.ID,
		OrganizationID: tc.OrganizationID,
		MissionRunID:   run.ID,
		WorkItemID:     wi.ID,
		AgentVersionID: agentVersionID,
		ModelProvider:  execRes.ProviderName,
		ModelName:      execRes.ModelName,
		Status:         exeStatus,
		OutputText:     execRes.OutputText,
		ToolCallsJSON:  string(toolCallsBytes),
		InputTokens:    execRes.InputTokens,
		OutputTokens:   execRes.OutputTokens,
		CostMicroUSD:   execRes.CostMicroUSD,
		ErrorMessage:   errMsg,
		PayloadHash:    payloadHash,
		FinishedAt:     &finishedAt,
		SealedAt:       &finishedAt,
		UpdatedAt:      finishedAt,
	}

	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.missions.SealExecution(txCtx, tc, sealed, dommsn.ExecutionRunning); err != nil {
			return err
		}
		if execRes.InputTokens > 0 || execRes.OutputTokens > 0 {
			if err := s.usage.Append(txCtx, domagt.UsageRecord{
				ID:             shared.NewID(shared.PrefixUsageRecord),
				OrganizationID: tc.OrganizationID,
				MissionRunID:   run.ID,
				ExecutionID:    exe.ID,
				ModelProvider:  execRes.ProviderName,
				ModelName:      execRes.ModelName,
				InputTokens:    execRes.InputTokens,
				OutputTokens:   execRes.OutputTokens,
				CostMicroUSD:   execRes.CostMicroUSD,
				CreatedAt:      finishedAt,
			}); err != nil {
				return err
			}
		}
		if err := s.appendEvidence(txCtx, tc, run.ID, domgov.EvidenceExecutionSealed, exe.ID, exeCanonical, payloadHash, finishedAt); err != nil {
			return err
		}
		if len(dispatched) > 0 {
			if err := s.persistProtocolItems(txCtx, tc, dispatched); err != nil {
				return err
			}
		}
		if err := s.missions.TransitionWorkItemStatus(txCtx, tc, wi.ID, dommsn.WorkItemRunning, wiStatus, finishedAt); err != nil {
			return err
		}
		if wiStatus == dommsn.WorkItemSucceeded && wi.Step == stepExecute && wi.ParentNodeKey != "" {
			updated, listErr := s.missions.ListWorkItemsByRun(txCtx, tc, run.ID)
			if listErr != nil {
				return listErr
			}
			// A multi-step team execution only completes the team node after every execute step succeeds.
			pendingSibling := false
			for _, item := range updated {
				if superseded(item.ID, updated) || item.Step != stepExecute || item.ParentNodeKey != wi.ParentNodeKey {
					continue
				}
				if item.ID != wi.ID && item.Status != dommsn.WorkItemSucceeded {
					pendingSibling = true
					break
				}
			}
			if !pendingSibling {
				parentID := ""
				for _, item := range updated {
					if item.NodeKey == wi.ParentNodeKey && !superseded(item.ID, updated) {
						parentID = item.ID
						break
					}
				}
				if parentID != "" {
					if err := s.missions.TransitionWorkItemStatus(txCtx, tc, parentID, dommsn.WorkItemRunning, dommsn.WorkItemSucceeded, finishedAt); err != nil {
						return err
					}
				}
			}
		}
		if wiStatus == dommsn.WorkItemSucceeded {
			updatedItems, err := s.missions.ListWorkItemsByRun(txCtx, tc, run.ID)
			if err != nil {
				return err
			}
			if shouldPauseAfter(wi, updatedItems) {
				if pauseOut != nil {
					*pauseOut = true
				}
			} else if err := unlockReadyWorkItems(s, txCtx, tc, updatedItems, finishedAt); err != nil {
				return err
			}
		}
		return execErr
	})
}

// FinalizeRun seals any newly generated artifacts into evidence_ledger and completes the MissionRun & Mission via CAS.
func (s *Service) FinalizeRun(ctx context.Context, tc tenancy.TenantContext, runID string, failedErr string) error {
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return err
	}
	now := s.clock.NowUTC()
	runTarget := dommsn.RunCompleted
	msnTarget := dommsn.MissionCompleted
	event := "mission_run.completed"
	if failedErr != "" {
		runTarget = dommsn.RunFailed
		msnTarget = dommsn.MissionFailed
		event = "mission_run.failed"
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		arts, err := s.artifacts.ListByRun(txCtx, tc, runID)
		if err != nil {
			return err
		}
		existingEvd, err := s.evidence.ListEvidenceByRun(txCtx, tc, runID)
		if err != nil {
			return err
		}
		recordedArts := make(map[string]bool)
		for _, e := range existingEvd {
			if e.RecordType == domgov.EvidenceArtifactCreated {
				recordedArts[e.RecordID] = true
			}
		}
		for _, art := range arts {
			if recordedArts[art.ID] {
				continue
			}
			artHash, artCanonical, err := shared.PayloadHash(map[string]any{
				"artifact_id":    art.ID,
				"execution_id":   art.ExecutionID,
				"name":           art.Name,
				"storage_path":   art.StoragePath,
				"content_sha256": art.ContentSHA256,
				"size_bytes":     art.SizeBytes,
			})
			if err != nil {
				return err
			}
			if err := s.appendEvidence(txCtx, tc, runID, domgov.EvidenceArtifactCreated, art.ID, artCanonical, artHash, now); err != nil {
				return err
			}
		}

		if err := s.missions.TransitionRunStatus(txCtx, tc, run.ID, dommsn.RunRunning, runTarget, failedErr, now); err != nil {
			return err
		}
		return s.missions.TransitionMissionStatus(txCtx, tc, run.MissionID, dommsn.MissionRunning, msnTarget, now)
	})
	if err != nil {
		return err
	}
	s.dispatchWebhooks(ctx, tc, event, runID, map[string]any{"error": failedErr})
	return nil
}

// resolveCoveringTeam returns a project-linked or org team whose members cover
// workflow-pinned agent_ids. Empty string means fall back to solo Agent (team_id NULL).
func (s *Service) resolveCoveringTeam(ctx context.Context, tc tenancy.TenantContext, projectID, wfTemplateID string) (string, error) {
	if explicit, err := s.workflowExplicitTeamID(ctx, tc, wfTemplateID); err != nil || explicit != "" {
		return explicit, err
	}
	needed, err := s.workflowPinnedAgents(ctx, tc, wfTemplateID)
	if err != nil {
		return "", err
	}
	if len(needed) == 0 {
		return "", nil
	}
	tryPick := func(cands []domtm.Team) (string, error) {
		for _, cand := range cands {
			if cand.Status == domtm.StatusArchived {
				continue
			}
			ok, coverErr := s.teamCoversAgents(ctx, tc, cand.ID, needed)
			if coverErr != nil {
				return "", coverErr
			}
			if ok {
				return cand.ID, nil
			}
		}
		return "", nil
	}
	linked, err := s.teams.ListByProject(ctx, tc, projectID)
	if err != nil {
		return "", err
	}
	if id, err := tryPick(linked); err != nil || id != "" {
		return id, err
	}
	all, err := s.teams.List(ctx, tc)
	if err != nil {
		return "", err
	}
	return tryPick(all)
}

func (s *Service) templateStages(ctx context.Context, tc tenancy.TenantContext, templateID string) ([]domwf.StageSpec, error) {
	tpl, err := s.wfTemplates.FindByID(ctx, tc, templateID)
	if err != nil {
		return nil, err
	}
	var stages []domwf.StageSpec
	if err := json.Unmarshal([]byte(tpl.StagesJSON), &stages); err != nil {
		return nil, err
	}
	return stages, nil
}

// resolveSoloMembers builds synthetic team members from workflow-pinned agents
// (or org default agent) for team_id=NULL missions.
func (s *Service) resolveSoloMembers(ctx context.Context, tc tenancy.TenantContext, wfTemplateID string) ([]domtm.MemberSpec, string, error) {
	ids, err := s.workflowPinnedAgents(ctx, tc, wfTemplateID)
	if err != nil {
		return nil, "", err
	}
	if len(ids) == 0 {
		agents, listErr := s.agents.List(ctx, tc)
		if listErr != nil {
			return nil, "", listErr
		}
		for _, a := range agents {
			if a.Status == domagt.StatusArchived {
				continue
			}
			ids = append(ids, a.ID)
			break
		}
	}
	if len(ids) == 0 {
		return nil, "", fmt.Errorf("%w: no agent available for solo mission", shared.ErrNotFound)
	}
	members := make([]domtm.MemberSpec, 0, len(ids))
	for i, id := range ids {
		agt, findErr := s.agents.FindByID(ctx, tc, id)
		if findErr != nil {
			return nil, "", findErr
		}
		if agt.Status == domagt.StatusArchived {
			return nil, "", fmt.Errorf("%w: agent %s is not usable", shared.ErrInvalidArgument, id)
		}
		members = append(members, domtm.MemberSpec{
			AgentID:        agt.ID,
			Responsibility: fmt.Sprintf("solo_%02d", i+1),
			Enabled:        true,
		})
	}
	return members, members[0].AgentID, nil
}

func (s *Service) buildPlanForMembers(ctx context.Context, tc tenancy.TenantContext, wfTemplateID, goal string) (domwf.MissionPlan, error) {
	stages, err := s.templateStages(ctx, tc, wfTemplateID)
	if err != nil {
		return domwf.MissionPlan{}, err
	}
	plan, err := buildDefaultDAGPlan(goal, stages)
	if err != nil {
		return domwf.MissionPlan{}, err
	}
	return s.materializeTeamNodes(ctx, tc, goal, plan)
}

func (s *Service) validatePlanWithMembers(ctx context.Context, tc tenancy.TenantContext, members []domtm.MemberSpec, wfTemplateID string, plan domwf.MissionPlan) ([]domwf.PlanNode, error) {
	stages, err := s.templateStages(ctx, tc, wfTemplateID)
	if err != nil {
		return nil, err
	}
	var agentStages []domwf.StageSpec
	for _, st := range stages {
		if domwf.IsApprovalStage(st) {
			continue
		}
		agentStages = append(agentStages, st)
	}
	allowed := make(map[string]bool, len(members))
	for _, m := range members {
		if memberActive(m) {
			allowed[m.AgentID] = true
		}
	}
	for _, st := range stages {
		if id := strings.TrimSpace(st.AgentID); id != "" {
			allowed[id] = true
		}
	}
	for _, n := range plan.Nodes {
		if n.AgentID != "" {
			allowed[n.AgentID] = true
		}
	}
	return domwf.ValidatePlan(plan, agentStages, allowed, 32)
}

// workflowExplicitTeamID returns the unique team bound to a workflow stage (executor_kind=team
// with team_id). Empty means the workflow has no single explicit team node.
func (s *Service) workflowExplicitTeamID(ctx context.Context, tc tenancy.TenantContext, wfTemplateID string) (string, error) {
	stages, err := s.templateStages(ctx, tc, wfTemplateID)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	var ids []string
	for _, st := range stages {
		id := strings.TrimSpace(st.TeamID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) != 1 {
		return "", nil
	}
	tm, err := s.teams.FindByID(ctx, tc, ids[0])
	if err != nil {
		return "", err
	}
	if tm.Status == domtm.StatusArchived {
		return "", fmt.Errorf("%w: team %s is archived", shared.ErrInvalidArgument, ids[0])
	}
	return ids[0], nil
}

func (s *Service) workflowPinnedAgents(ctx context.Context, tc tenancy.TenantContext, wfTemplateID string) ([]string, error) {
	stages, err := s.templateStages(ctx, tc, wfTemplateID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, st := range stages {
		id := strings.TrimSpace(st.AgentID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

func (s *Service) teamCoversAgents(ctx context.Context, tc tenancy.TenantContext, teamID string, agentIDs []string) (bool, error) {
	if len(agentIDs) == 0 {
		return true, nil
	}
	tm, err := s.teams.FindByID(ctx, tc, teamID)
	if err != nil {
		return false, err
	}
	var members []domtm.MemberSpec
	if err := json.Unmarshal([]byte(tm.MembersJSON), &members); err != nil {
		return false, err
	}
	have := map[string]bool{}
	for _, m := range members {
		if memberActive(m) {
			have[m.AgentID] = true
		}
	}
	for _, id := range agentIDs {
		if !have[id] {
			return false, nil
		}
	}
	return true, nil
}

func (s *Service) buildPlanForTeam(ctx context.Context, tc tenancy.TenantContext, teamID, wfTemplateID, goal string) (domwf.MissionPlan, error) {
	if _, err := s.teams.FindByID(ctx, tc, teamID); err != nil {
		return domwf.MissionPlan{}, err
	}
	stages, err := s.templateStages(ctx, tc, wfTemplateID)
	if err != nil {
		return domwf.MissionPlan{}, err
	}
	plan, err := buildDefaultDAGPlan(goal, stages)
	if err != nil {
		return domwf.MissionPlan{}, err
	}
	return s.materializeTeamNodes(ctx, tc, goal, plan)
}

func (s *Service) validateCandidatePlan(ctx context.Context, tc tenancy.TenantContext, teamID, wfTemplateID string, plan domwf.MissionPlan) ([]domwf.PlanNode, error) {
	tm, err := s.teams.FindByID(ctx, tc, teamID)
	if err != nil {
		return nil, err
	}
	stages, err := s.templateStages(ctx, tc, wfTemplateID)
	if err != nil {
		return nil, err
	}
	var members []domtm.MemberSpec
	_ = json.Unmarshal([]byte(tm.MembersJSON), &members)
	var agentStages []domwf.StageSpec
	for _, st := range stages {
		if domwf.IsApprovalStage(st) {
			continue
		}
		agentStages = append(agentStages, st)
	}
	allowedAgents := make(map[string]bool, len(members))
	for _, m := range members {
		if memberActive(m) {
			allowedAgents[m.AgentID] = true
		}
	}
	for _, st := range stages {
		if id := strings.TrimSpace(st.AgentID); id != "" {
			allowedAgents[id] = true
		}
	}
	for _, n := range plan.Nodes {
		if n.AgentID != "" {
			allowedAgents[n.AgentID] = true
		}
	}
	return domwf.ValidatePlan(plan, agentStages, allowedAgents, 32)
}

func (s *Service) materializeTeamNodes(ctx context.Context, tc tenancy.TenantContext, goal string, plan domwf.MissionPlan) (domwf.MissionPlan, error) {
	for i, n := range plan.Nodes {
		if strings.TrimSpace(n.TeamID) == "" {
			continue
		}
		tm, err := s.teams.FindByID(ctx, tc, n.TeamID)
		if err != nil {
			return domwf.MissionPlan{}, err
		}
		if tm.Status == domtm.StatusArchived || strings.TrimSpace(tm.LeadAgentID) == "" {
			return domwf.MissionPlan{}, fmt.Errorf("%w: team %s is not usable", shared.ErrInvalidArgument, n.TeamID)
		}
		var members []domtm.MemberSpec
		if err := json.Unmarshal([]byte(tm.MembersJSON), &members); err != nil {
			return domwf.MissionPlan{}, err
		}
		roster := make([]leadRosterMember, 0, len(members))
		for _, m := range members {
			if !memberActive(m) {
				continue
			}
			agt, aErr := s.agents.FindByID(ctx, tc, m.AgentID)
			if aErr != nil {
				return domwf.MissionPlan{}, aErr
			}
			var pol domagt.Policies
			_ = json.Unmarshal([]byte(agt.PoliciesJSON), &pol)
			roster = append(roster, leadRosterMember{
				AgentID:        m.AgentID,
				Responsibility: m.Responsibility,
				Instructions:   agt.Instructions,
				Tools:          strings.Join(pol.AllowedTools, ","),
			})
		}
		plan.Nodes[i].AgentID = tm.LeadAgentID
		if plan.Nodes[i].Role == "" {
			plan.Nodes[i].Role = domwf.RoleOther
		}
		plan.Nodes[i].Description = leadDispatchPrompt(goal, tm.LeadAgentID, roster)
	}
	return plan, nil
}

func (s *Service) ListSchedulableWork(ctx context.Context, tc tenancy.TenantContext, runID string) ([]PlannedWorkItem, error) {
	items, err := s.missions.ListWorkItemsByRun(ctx, tc, runID)
	if err != nil {
		return nil, err
	}
	out := make([]PlannedWorkItem, 0, len(items))
	for _, wi := range items {
		if wi.Status != dommsn.WorkItemPending && wi.Status != dommsn.WorkItemReady {
			continue
		}
		if superseded(wi.ID, items) {
			continue
		}
		var deps []string
		_ = json.Unmarshal([]byte(wi.DependsOnJSON), &deps)
		out = append(out, PlannedWorkItem{
			WorkItemID: wi.ID,
			NodeKey:    wi.NodeKey,
			StageName:  wi.StageName,
			StageRole:  wi.StageRole,
			DependsOn:  deps,
		})
	}
	return out, nil
}

// ensureProjectReposCloned clones every registered project_repo under the run root
// (ORDER BY id ASC). First repo is primary; any clone failure fails the work item.
func (s *Service) ensureProjectReposCloned(ctx context.Context, tc tenancy.TenantContext, projectID, missionRunID string) (listing string, primaryDir string, err error) {
	if s.tenancy == nil || strings.TrimSpace(projectID) == "" {
		return "", "", fmt.Errorf("%w: project_id is required for development clone", shared.ErrInvalidArgument)
	}
	if s.repo == nil {
		return "", "", fmt.Errorf("%w: vcs provider not configured", shared.ErrInvalidArgument)
	}
	repos, err := s.tenancy.ListProjectRepos(ctx, tc, projectID)
	if err != nil {
		return "", "", err
	}
	if len(repos) == 0 {
		return "", "", fmt.Errorf("%w: project has no registered repositories", shared.ErrInvalidArgument)
	}
	root := s.repo.RunDir(tc.WorkspaceID, projectID, missionRunID)
	primary := repos[0]
	if err := s.repo.MarkPrimary(root, primary.ID); err != nil {
		return "", "", err
	}
	var b strings.Builder
	for i, repo := range repos {
		dest := s.repo.RepoDir(tc.WorkspaceID, projectID, missionRunID, repo.ID)
		var files string
		var cloneErr error
		if s.repo.IsSSHURL(repo.CloneURL) {
			pem, pemErr := s.resolveDeployPrivateKey(ctx, tc, repo)
			if pemErr != nil {
				return "", "", pemErr
			}
			if pem == "" {
				return "", "", fmt.Errorf("%w: SSH repo requires an active deploy credential", shared.ErrInvalidArgument)
			}
			files, cloneErr = s.repo.CloneSSH(ctx, repo.CloneURL, dest, pem)
		} else {
			token, tokErr := s.resolveRepoReadTokenByURL(ctx, tc, repo)
			if tokErr != nil {
				return "", "", tokErr
			}
			files, cloneErr = s.repo.CloneHTTPS(ctx, repo.CloneURL, dest, token)
		}
		if cloneErr != nil {
			return "", "", cloneErr
		}
		role := "secondary"
		if i == 0 {
			role = "primary"
			primaryDir = dest
		}
		fmt.Fprintf(&b, "#### repo %s (%s)\nclone_url: %s\npath: %s\n%s\n\n", repo.ID, role, repo.CloneURL, dest, files)
	}
	return strings.TrimSpace(b.String()), primaryDir, nil
}

// PushMissionBranch creates ai/task-<run> on the primary clone and pushes via SSH deploy key.
// Human Gate: only completed runs (final approval already applied) may push; remote branch must not exist.
func (s *Service) PushMissionBranch(ctx context.Context, tc tenancy.TenantContext, runID string) (string, error) {
	if !tc.Role.CanWriteResources() {
		return "", shared.ErrForbidden
	}
	if s.tenancy == nil {
		return "", fmt.Errorf("%w: tenancy not configured", shared.ErrInvalidArgument)
	}
	if s.repo == nil {
		return "", fmt.Errorf("%w: vcs provider not configured", shared.ErrInvalidArgument)
	}
	run, err := s.missions.FindRun(ctx, tc, runID)
	if err != nil {
		return "", err
	}
	if run.Status != dommsn.RunCompleted {
		return "", fmt.Errorf("%w: vcs push requires completed mission run (approve Human Gate first); status=%s", shared.ErrForbidden, run.Status)
	}
	msn, err := s.missions.FindMission(ctx, tc, run.MissionID)
	if err != nil {
		return "", err
	}
	if spec, ok, specErr := s.findRunSpec(ctx, tc, run.ID); specErr != nil {
		return "", specErr
	} else if ok {
		if explicit, allowed := domwf.PushPolicy(spec.Stages); explicit && !allowed {
			return "", shared.NewMessageError(shared.ErrForbidden, "error.workflow_push_not_prepared")
		}
	}
	repos, err := s.tenancy.ListProjectRepos(ctx, tc, msn.ProjectID)
	if err != nil {
		return "", err
	}
	if len(repos) == 0 {
		return "", fmt.Errorf("%w: project has no repositories", shared.ErrInvalidArgument)
	}
	primary := repos[0]
	if !s.repo.IsSSHURL(primary.CloneURL) {
		return "", fmt.Errorf("%w: primary repo must use SSH for push", shared.ErrInvalidArgument)
	}
	pem, err := s.resolveDeployPrivateKey(ctx, tc, primary)
	if err != nil {
		return "", err
	}
	if pem == "" {
		return "", fmt.Errorf("%w: deploy credential required for push", shared.ErrInvalidArgument)
	}
	patchText, err := s.loadChangePatch(ctx, tc, run.ID)
	if err != nil {
		return "", err
	}
	dest := s.repo.RepoDir(tc.WorkspaceID, msn.ProjectID, run.ID, primary.ID)
	if !s.repo.IsCloned(dest) {
		if _, _, err := s.ensureProjectReposCloned(ctx, tc, msn.ProjectID, run.ID); err != nil {
			return "", err
		}
	}
	branch := "ai/task-" + run.ID
	if err := s.repo.Push(ctx, dest, pem, branch, domvcs.PushOptions{UnifiedDiff: patchText}); err != nil {
		return "", err
	}
	_ = s.gov.AppendAuditLog(ctx, tc.OrganizationID, tc.UserID, "vcs.branch_pushed", "mission_run", run.ID, "success", tc.RequestID, map[string]any{
		"branch":  branch,
		"repo_id": primary.ID,
	})
	if _, err := s.gov.RecordEvent(ctx, tc, "vcs_branch_pushed", map[string]any{
		"mission_run_id": run.ID,
		"branch":         branch,
		"repo_id":        primary.ID,
	}); err != nil {
		// audit already written; event is best-effort
		_ = err
	}
	return branch, nil
}

func (s *Service) loadChangePatch(ctx context.Context, tc tenancy.TenantContext, runID string) (string, error) {
	if s.storage == nil {
		return "", fmt.Errorf("%w: artifact storage not configured", shared.ErrInvalidArgument)
	}
	arts, err := s.artifacts.ListByRun(ctx, tc, runID)
	if err != nil {
		return "", err
	}
	var chosen *dommsn.Artifact
	items, itemErr := s.missions.ListWorkItemsByRun(ctx, tc, runID)
	if itemErr != nil {
		return "", itemErr
	}
	for i := range arts {
		a := &arts[i]
		if a.Name != "change.patch" && a.ArtifactType != "code_patch" {
			continue
		}
		if a.ExecutionID != "" {
			exe, err := s.missions.FindExecution(ctx, tc, a.ExecutionID)
			if err == nil && superseded(exe.WorkItemID, items) {
				continue
			}
		}
		chosen = a
	}
	if chosen == nil {
		return "", fmt.Errorf("%w: change.patch artifact required before push", shared.ErrInvalidArgument)
	}
	rc, err := s.storage.Get(ctx, chosen.StoragePath)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	raw, err := io.ReadAll(rc)
	if err != nil {
		return "", err
	}
	text := string(raw)
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("%w: change.patch is empty", shared.ErrInvalidArgument)
	}
	return text, nil
}

func (s *Service) resolveDeployPrivateKey(ctx context.Context, tc tenancy.TenantContext, repo tenancy.ProjectRepo) (string, error) {
	credID := strings.TrimSpace(repo.DeployCredentialID)
	if credID == "" {
		if c, ok, err := s.tenancy.FindDefaultDeployCredential(ctx, tc, tenancy.DeployScopeProject, repo.ProjectID); err != nil {
			return "", err
		} else if ok {
			credID = c.ID
		}
	}
	if credID == "" {
		proj, err := s.tenancy.FindProject(ctx, tc, repo.ProjectID)
		if err != nil {
			return "", err
		}
		if c, ok, err := s.tenancy.FindDefaultDeployCredential(ctx, tc, tenancy.DeployScopeWorkspace, proj.WorkspaceID); err != nil {
			return "", err
		} else if ok {
			credID = c.ID
		}
	}
	if credID == "" {
		return "", nil
	}
	cred, err := s.tenancy.FindDeployCredential(ctx, tc, credID)
	if err != nil {
		return "", err
	}
	if cred.Status != "active" {
		return "", fmt.Errorf("%w: deploy credential is not active", shared.ErrInvalidArgument)
	}
	sec, err := s.secrets.FindByID(ctx, tc, cred.SecretID)
	if err != nil {
		return "", err
	}
	if sec.Status != domgov.SecretStatusActive {
		return "", fmt.Errorf("%w: deploy key secret is not active", shared.ErrInvalidArgument)
	}
	return s.cipher.Decrypt(sec.CiphertextB64, sec.NonceB64, sec.KeyVersion)
}

// resolveRepoReadTokenByURL loads an optional read-only Git token for one project_repo row.
// Plaintext never enters snapshots; only SecretID is stored on project_repos.
func (s *Service) resolveRepoReadTokenByURL(ctx context.Context, tc tenancy.TenantContext, repo tenancy.ProjectRepo) (string, error) {
	secretID := strings.TrimSpace(repo.SecretID)
	if secretID == "" {
		return "", nil
	}
	sec, err := s.secrets.FindByID(ctx, tc, secretID)
	if err != nil {
		return "", err
	}
	if sec.Status != domgov.SecretStatusActive {
		return "", fmt.Errorf("%w: repository secret is not active", shared.ErrInvalidArgument)
	}
	plain, err := s.cipher.Decrypt(sec.CiphertextB64, sec.NonceB64, sec.KeyVersion)
	if err != nil {
		return "", err
	}
	return plain, nil
}

func (s *Service) resolveProvider(ctx context.Context, tc tenancy.TenantContext, runProviderIDPtr *string, agentProviderID, agentModel string) (domrt.ModelProvider, string, error) {
	var providerCfg *domagt.ModelProviderConfig
	var apiKey string
	pickID := ""
	if runProviderIDPtr != nil && strings.TrimSpace(*runProviderIDPtr) != "" {
		pickID = strings.TrimSpace(*runProviderIDPtr)
	} else if id := strings.TrimSpace(agentProviderID); id != "" {
		pickID = id
	}
	if pickID != "" {
		cfg, err := s.providers.FindByID(ctx, tc, pickID)
		if err != nil {
			return nil, "", err
		}
		providerCfg = &cfg
	} else if defCfg, ok, err := s.providers.FindDefault(ctx, tc); err == nil && ok {
		providerCfg = &defCfg
	}
	if providerCfg != nil && providerCfg.SecretID != "" {
		sec, err := s.secrets.FindByID(ctx, tc, providerCfg.SecretID)
		if err != nil {
			return nil, "", err
		}
		apiKey, err = s.cipher.Decrypt(sec.CiphertextB64, sec.NonceB64, sec.KeyVersion)
		if err != nil {
			return nil, "", err
		}
	}
	provider, err := s.providerBuilder.Build(providerCfg, apiKey)
	if err != nil {
		return nil, "", err
	}
	modelName := agentModel
	if (modelName == "" || modelName == "default") && providerCfg != nil && providerCfg.DefaultModel != "" {
		modelName = providerCfg.DefaultModel
	}
	if modelName == "" || modelName == "default" {
		modelName = "mock-mosaic-1"
	}
	return provider, modelName, nil
}

func (s *Service) appendEvidence(ctx context.Context, tc tenancy.TenantContext, runID string, recType domgov.EvidenceRecordType, recordID string, canonical []byte, payloadHash string, ts time.Time) error {
	latest, hasLatest, err := s.evidence.LatestEvidence(ctx, tc, runID)
	if err != nil {
		return err
	}
	seq := 0
	prevHash := shared.GenesisPrevHash
	if hasLatest {
		seq = latest.Seq + 1
		prevHash = latest.ChainHash
	}
	return s.evidence.AppendEvidence(ctx, tc, domgov.EvidenceEntry{
		ID:             shared.NewID(shared.PrefixEvidence),
		OrganizationID: tc.OrganizationID,
		MissionRunID:   runID,
		Seq:            seq,
		RecordType:     recType,
		RecordID:       recordID,
		PayloadJSON:    string(canonical),
		PayloadHash:    payloadHash,
		PrevChainHash:  prevHash,
		ChainHash:      shared.ChainHash(prevHash, payloadHash),
		CreatedAt:      ts.UTC(),
	})
}

// memberActive treats omitted `enabled` (bootstrap / legacy JSON) as on when agent+version are set.
func memberActive(m domtm.MemberSpec) bool {
	if m.Enabled {
		return true
	}
	return strings.TrimSpace(m.AgentID) != ""
}

// stageTitle upper-cases the first character only when it is a single-byte ASCII letter.
// Slicing stageName[:1] on a multi-byte name (e.g. Chinese) produced invalid UTF-8 and made the
// run-detail JSON encoder fail with 500 (found by the P2-2 rename test).
func stageTitle(name string) string {
	if name == "" {
		return name
	}
	r, size := utf8.DecodeRuneInString(name)
	if r < utf8.RuneSelf && r >= 'a' && r <= 'z' {
		return strings.ToUpper(name[:size]) + name[size:]
	}
	return name
}

func buildDefaultDAGPlan(goal string, stages []domwf.StageSpec) (domwf.MissionPlan, error) {
	type staged struct {
		spec domwf.StageSpec
		idx  int
		name string
		key  string
	}
	built := make([]staged, 0, len(stages))
	nameToKey := make(map[string]string, len(stages))
	graphMode := false
	for idx, st := range stages {
		name := strings.ToLower(strings.TrimSpace(st.Name))
		if name == "" || domwf.IsApprovalStage(st) {
			continue
		}
		if _, dup := nameToKey[name]; dup {
			return domwf.MissionPlan{}, fmt.Errorf("%w: duplicate stage name %q", shared.ErrInvalidArgument, st.Name)
		}
		key := fmt.Sprintf("stage_%02d_%s", idx+1, name)
		nameToKey[name] = key
		for _, dep := range st.DependsOn {
			if strings.TrimSpace(dep) != "" {
				graphMode = true
			}
		}
		built = append(built, staged{spec: st, idx: idx, name: name, key: key})
	}

	nodes := make([]domwf.PlanNode, 0, len(built))
	var prevKey string
	for _, st := range built {
		agentID := strings.TrimSpace(st.spec.AgentID)
		teamID := strings.TrimSpace(st.spec.TeamID)
		if st.spec.ExecutorKind == domwf.ExecutorTeam || teamID != "" {
			if teamID == "" {
				return domwf.MissionPlan{}, fmt.Errorf("%w: stage %q must bind an existing team", shared.ErrInvalidArgument, st.spec.Name)
			}
			agentID = ""
		} else if agentID == "" {
			return domwf.MissionPlan{}, fmt.Errorf("%w: stage %q must bind an existing agent", shared.ErrInvalidArgument, st.spec.Name)
		}
		var deps []string
		if graphMode {
			for _, depName := range st.spec.DependsOn {
				depName = strings.ToLower(strings.TrimSpace(depName))
				if depName == "" {
					continue
				}
				depKey, ok := nameToKey[depName]
				if !ok {
					return domwf.MissionPlan{}, fmt.Errorf("%w: stage %q depends on unknown %q", shared.ErrInvalidArgument, st.spec.Name, depName)
				}
				deps = append(deps, depKey)
			}
		} else if prevKey != "" {
			deps = []string{prevKey}
		}
		nodes = append(nodes, domwf.PlanNode{
			Key:         st.key,
			Title:       fmt.Sprintf("%s: %s", stageTitle(st.name), goal),
			Description: fmt.Sprintf("Execute stage %q for mission goal: %s", st.name, goal),
			Stage:       st.name,
			Role:        domwf.ResolveStageRole(st.spec.StageRole, st.spec.Name),
			AgentID:     agentID,
			TeamID:      teamID,
			PauseAfter:  st.spec.PauseAfter,
			DependsOn:   deps,
			Priority:    len(stages) - st.idx,
		})
		prevKey = st.key
	}
	return domwf.MissionPlan{Nodes: nodes}, nil
}
