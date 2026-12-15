package orchestrator

import (
	"context"
	"encoding/json"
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
}

func researchPreset() scenePreset {
	return scenePreset{
		SceneType: "research",
		Roles: []presetRole{
			{
				Key:            "planner",
				Responsibility: "planning",
				Instructions:   "You are the team lead. Coordinate the roster and assemble their outputs. Do not write the research deliverable yourself. Decline when no member can do the work.",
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
	wfID, err := s.ensurePresetWorkflow(ctx, tc, preset, teamID)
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

	now := s.clock.NowUTC()
	agentIDs := make(map[string]string, len(preset.Roles))
	members := make([]domtm.MemberSpec, 0, len(preset.Roles))
	for _, d := range preset.Roles {
		roleText := text.Roles[d.Key]
		agentSeedKey := localization.PresetAgentSeedKey(preset.SceneType, d.Key)
		agt, err := s.resolvePresetAgent(ctx, tc, d, roleText, agentSeedKey, known.RoleNames[d.Key], now)
		if err != nil {
			return "", err
		}
		agentIDs[d.Key] = agt.ID
		members = append(members, domtm.MemberSpec{
			AgentID:        agt.ID,
			AgentVersionID: agt.CurrentVersionID,
			Responsibility: d.Responsibility,
			Enabled:        true,
		})
	}
	leadID := agentIDs["planner"]
	if leadID == "" && len(members) > 0 {
		leadID = members[0].AgentID
	}
	ensureLead := func(tm domtm.Team) (string, error) {
		ver, err := s.teams.FindVersionByID(ctx, tc, tm.CurrentVersionID)
		if err != nil {
			return "", err
		}
		if ver.LeadAgentID == leadID && leadID != "" {
			return tm.ID, nil
		}
		_, _, err = s.UpdateTeam(ctx, tc, tm.ID, UpdateTeamInput{LeadAgentID: leadID, Members: members})
		return tm.ID, err
	}

	if tm, ok, err := s.teams.FindBySeedKey(ctx, tc, teamSeedKey); err != nil {
		return "", err
	} else if ok {
		return ensureLead(tm)
	}
	if tm, ok, err := s.teams.StampSeedKeyByNames(ctx, tc, teamSeedKey, known.TeamNames); err != nil {
		return "", err
	} else if ok {
		return ensureLead(tm)
	}

	tm, _, err := s.CreateTeam(ctx, tc, CreateTeamInput{
		WorkspaceID: workspaceID,
		Name:        text.TeamName,
		Description: text.TeamDescription,
		SeedKey:     teamSeedKey,
		LeadAgentID: leadID,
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

func presetTeamStages(teamID string) []domwf.StageSpec {
	return []domwf.StageSpec{
		{Name: "team", Required: true, ExecutorKind: domwf.ExecutorTeam, TeamID: teamID, StageRole: domwf.RoleOther},
		{Name: "human_approval", Required: true, RequiresApproval: true, StageRole: domwf.RoleReview},
	}
}

func (s *Service) ensurePresetWorkflow(ctx context.Context, tc tenancy.TenantContext, preset scenePreset, teamID string) (string, error) {
	locale := tenancy.ResolveLocale(tc.UserLocale)
	text := localization.PresetTextFor(locale, preset.SceneType)
	known := localization.PresetKnownNamesFor(preset.SceneType)
	seedKey := localization.PresetWorkflowSeedKey(preset.SceneType)

	stages := presetTeamStages(teamID)
	ensurePinned := func(wf domwf.Template) (string, error) {
		if err := s.ensurePresetWorkflowPinned(ctx, tc, wf, stages); err != nil {
			return "", err
		}
		return wf.ID, nil
	}
	if wf, ok, err := s.wfTemplates.FindBySeedKey(ctx, tc, seedKey); err != nil {
		return "", err
	} else if ok {
		return ensurePinned(wf)
	}
	if wf, ok, err := s.wfTemplates.StampSeedKeyByNames(ctx, tc, seedKey, known.WorkflowNames); err != nil {
		return "", err
	} else if ok {
		return ensurePinned(wf)
	}
	tpl, _, err := s.CreateWorkflowTemplate(ctx, tc, CreateWorkflowInput{
		Name:        text.WorkflowName,
		Description: text.WorkflowDescription,
		SeedKey:     seedKey,
		Stages:      stages,
	})
	if err != nil {
		return "", err
	}
	return tpl.ID, nil
}

// ensurePresetWorkflowPinned appends a version whose only executors are one team node and a human gate.
func (s *Service) ensurePresetWorkflowPinned(ctx context.Context, tc tenancy.TenantContext, wf domwf.Template, pinned []domwf.StageSpec) error {
	versions, err := s.wfTemplates.ListVersions(ctx, tc, wf.ID)
	if err != nil {
		return err
	}
	if len(versions) > 0 && len(pinned) > 0 {
		var existing []domwf.StageSpec
		if err := json.Unmarshal([]byte(versions[len(versions)-1].StagesJSON), &existing); err == nil {
			for _, st := range existing {
				if st.ExecutorKind == domwf.ExecutorTeam && st.TeamID == pinned[0].TeamID {
					return nil
				}
			}
		}
	}
	_, _, err = s.UpdateWorkflowTemplate(ctx, tc, wf.ID, UpdateWorkflowInput{Stages: pinned})
	return err
}
