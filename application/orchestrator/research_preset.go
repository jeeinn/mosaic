package orchestrator

import (
	"context"
	"fmt"
	"strings"
	"time"

	"mosaic/application/localization"
	domagt "mosaic/domain/agent"
	"mosaic/domain/shared"
	domtm "mosaic/domain/team"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

// StartPresetMissionInput is the zero-config scene-card payload (topic only; project falls back to bootstrap).
type StartPresetMissionInput struct {
	Topic           string
	RepoURL         string
	ProjectID       string
	ModelProviderID string
}

// StartResearchTeamMissionInput keeps the Demo A call site stable.
type StartResearchTeamMissionInput = StartPresetMissionInput

type presetRole struct {
	Key            string
	Responsibility string
	Instructions   string
	AllowedTools   []string
}

type scenePreset struct {
	SceneType string
	Roles     []presetRole
	Stages    []domwf.StageSpec
}

func researchPreset() scenePreset {
	return scenePreset{
		SceneType: "research",
		Roles: []presetRole{
			{
				Key:            "planner",
				Responsibility: "planning",
				Instructions:   "Break down the research objective into clear dimensions, evaluation criteria, and information gaps.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Key:            "researcher",
				Responsibility: "research",
				Instructions:   "Gather factual evidence, architecture details, and comparisons relevant to the research objective.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Key:            "analyst",
				Responsibility: "analysis",
				Instructions:   "Synthesize collected evidence, highlight trade-offs, risks, and quantitative/qualitative comparisons.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Key:            "writer",
				Responsibility: "report",
				Instructions:   "Write a thorough Markdown technical selection report and save it via artifact.markdown.create.",
				AllowedTools:   []string{"project.read", "artifact.markdown.create"},
			},
			{
				Key:            "reviewer",
				Responsibility: "review",
				Instructions:   "Audit completeness, factual consistency, citations, and executive readiness before Human Approval.",
				AllowedTools:   []string{"project.read"},
			},
		},
		Stages: []domwf.StageSpec{
			{Name: "planning", Required: true, StageRole: domwf.RolePlanning},
			{Name: "research", Required: true, StageRole: domwf.RoleResearch},
			{Name: "analysis", Required: true, StageRole: domwf.RoleResearch},
			{Name: "report", Required: true, StageRole: domwf.RoleReport},
			{Name: "review", Required: true, StageRole: domwf.RoleReview},
			{Name: "human_approval", Required: true, RequiresApproval: true},
		},
	}
}

// StartDefaultResearchTeamMission implements PRD.md Demo A (Stage 2):
// Zero-config 5-Agent Research Team (Planner -> Researcher -> Analyst -> Writer -> Reviewer -> Human Approval).
func (s *Service) StartDefaultResearchTeamMission(ctx context.Context, tc tenancy.TenantContext, in StartResearchTeamMissionInput) (SubmitTeamMissionResult, error) {
	return s.startScenePresetMission(ctx, tc, in, researchPreset(), "research topic is required")
}

func (s *Service) startScenePresetMission(ctx context.Context, tc tenancy.TenantContext, in StartPresetMissionInput, preset scenePreset, emptyTopic string) (SubmitTeamMissionResult, error) {
	if !tc.Role.CanWriteResources() {
		return SubmitTeamMissionResult{}, shared.ErrForbidden
	}
	topic := strings.TrimSpace(in.Topic)
	if topic == "" {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: %s", shared.ErrInvalidArgument, emptyTopic)
	}

	projectID := strings.TrimSpace(in.ProjectID)
	workspaceID := tc.WorkspaceID
	if projectID == "" || workspaceID == "" {
		boot, ok, err := s.tenancy.FindBootstrapState(ctx, tc.UserID)
		if err != nil {
			return SubmitTeamMissionResult{}, err
		}
		if ok && boot.DefaultOrganizationID == tc.OrganizationID {
			if projectID == "" {
				projectID = boot.DefaultProjectID
			}
			if workspaceID == "" {
				workspaceID = boot.DefaultWorkspaceID
			}
		}
		if projectID == "" {
			projs, err := s.tenancy.ListProjects(ctx, tc, "")
			if err != nil || len(projs) == 0 {
				return SubmitTeamMissionResult{}, fmt.Errorf("%w: no project available in organization", shared.ErrNotFound)
			}
			projectID = projs[0].ID
			if workspaceID == "" {
				workspaceID = projs[0].WorkspaceID
			}
		}
	}

	teamID, err := s.ensurePresetTeam(ctx, tc, workspaceID, preset)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	wfID, err := s.ensurePresetWorkflow(ctx, tc, preset)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	return s.SubmitTeamMission(ctx, tc, SubmitTeamMissionInput{
		ProjectID:          projectID,
		TeamID:             teamID,
		WorkflowTemplateID: wfID,
		Goal:               topic,
		ModelProviderID:    in.ModelProviderID,
		EntrySource:        "preset",
		SceneType:          preset.SceneType,
		ExecuteNow:         true,
	})
}

func (s *Service) ensurePresetTeam(ctx context.Context, tc tenancy.TenantContext, workspaceID string, preset scenePreset) (string, error) {
	locale := tenancy.ResolveLocale(tc.UserLocale)
	text := localization.PresetTextFor(locale, preset.SceneType)
	known := localization.PresetKnownNamesFor(preset.SceneType)
	teamSeedKey := localization.PresetTeamSeedKey(preset.SceneType)

	if tm, ok, err := s.teams.FindBySeedKey(ctx, tc, teamSeedKey); err != nil {
		return "", err
	} else if ok {
		return tm.ID, nil
	}
	if tm, ok, err := s.teams.StampSeedKeyByNames(ctx, tc, teamSeedKey, known.TeamNames); err != nil {
		return "", err
	} else if ok {
		return tm.ID, nil
	}

	now := s.clock.NowUTC()
	members := make([]domtm.MemberSpec, 0, len(preset.Roles))
	for _, d := range preset.Roles {
		roleText := text.Roles[d.Key]
		agentSeedKey := localization.PresetAgentSeedKey(preset.SceneType, d.Key)
		agt, err := s.resolvePresetAgent(ctx, tc, d, roleText, agentSeedKey, known.RoleNames[d.Key], now)
		if err != nil {
			return "", err
		}
		members = append(members, domtm.MemberSpec{
			AgentID:        agt.ID,
			AgentVersionID: agt.CurrentVersionID,
			Responsibility: d.Responsibility,
			Enabled:        true,
		})
	}

	tm, _, err := s.CreateTeam(ctx, tc, CreateTeamInput{
		WorkspaceID: workspaceID,
		Name:        text.TeamName,
		Description: text.TeamDescription,
		SeedKey:     teamSeedKey,
		Members:     members,
	})
	if err != nil {
		return "", err
	}
	return tm.ID, nil
}

func (s *Service) resolvePresetAgent(ctx context.Context, tc tenancy.TenantContext, d presetRole, roleText localization.PresetRoleText, agentSeedKey string, knownNames []string, now time.Time) (domagt.Agent, error) {
	if agt, ok, err := s.agents.FindBySeedKey(ctx, tc, agentSeedKey); err != nil {
		return domagt.Agent{}, err
	} else if ok {
		return agt, nil
	}
	if agt, ok, err := s.agents.StampSeedKeyByNames(ctx, tc, agentSeedKey, knownNames); err != nil {
		return domagt.Agent{}, err
	} else if ok {
		return agt, nil
	}

	agentID := shared.NewID(shared.PrefixAgent)
	verID := shared.NewID(shared.PrefixAgentVersion)
	pol := domagt.Policies{AllowedTools: d.AllowedTools}.WithDefaults()
	caps := []string{d.Responsibility}
	_, capsRaw, _ := shared.PayloadHash(caps)
	_, polRaw, _ := shared.PayloadHash(pol)
	verHash, _, _ := shared.PayloadHash(map[string]any{
		"agent_id": agentID, "version_number": 1, "instructions": d.Instructions,
		"model_name": "default", "capabilities": caps, "policies": pol,
	})
	createdAt := now.UTC()
	agt := domagt.Agent{
		ID:               agentID,
		OrganizationID:   tc.OrganizationID,
		Name:             roleText.Name,
		Description:      roleText.Description,
		CurrentVersionID: verID,
		SeedKey:          agentSeedKey,
		Status:           domagt.StatusActive,
		CreatedAt:        createdAt,
		UpdatedAt:        createdAt,
	}
	ver := domagt.AgentVersion{
		ID:               verID,
		OrganizationID:   tc.OrganizationID,
		AgentID:          agentID,
		VersionNumber:    1,
		Instructions:     d.Instructions,
		ModelName:        "default",
		CapabilitiesJSON: string(capsRaw),
		PoliciesJSON:     string(polRaw),
		PayloadHash:      verHash,
		CreatedAt:        createdAt,
	}
	if err := s.agents.CreateWithVersion(ctx, tc, agt, ver); err != nil {
		return domagt.Agent{}, err
	}
	return agt, nil
}

func (s *Service) ensurePresetWorkflow(ctx context.Context, tc tenancy.TenantContext, preset scenePreset) (string, error) {
	locale := tenancy.ResolveLocale(tc.UserLocale)
	text := localization.PresetTextFor(locale, preset.SceneType)
	known := localization.PresetKnownNamesFor(preset.SceneType)
	seedKey := localization.PresetWorkflowSeedKey(preset.SceneType)

	if wf, ok, err := s.wfTemplates.FindBySeedKey(ctx, tc, seedKey); err != nil {
		return "", err
	} else if ok {
		return wf.ID, nil
	}
	if wf, ok, err := s.wfTemplates.StampSeedKeyByNames(ctx, tc, seedKey, known.WorkflowNames); err != nil {
		return "", err
	} else if ok {
		return wf.ID, nil
	}
	tpl, _, err := s.CreateWorkflowTemplate(ctx, tc, CreateWorkflowInput{
		Name:        text.WorkflowName,
		Description: text.WorkflowDescription,
		SeedKey:     seedKey,
		Stages:      preset.Stages,
	})
	if err != nil {
		return "", err
	}
	return tpl.ID, nil
}
