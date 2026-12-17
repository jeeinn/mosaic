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
	// Policies is an optional guardrail override for this preset mission only.
	Policies domagt.Policies
}

// StartResearchTeamMissionInput keeps the Demo A call site stable.
type StartResearchTeamMissionInput = StartPresetMissionInput

// StartDefaultResearchTeamMission implements PRD.md Demo A (Stage 2):
// Zero-config 5-Agent Research Team (Planner -> Researcher -> Analyst -> Writer -> Reviewer -> Human Approval).
func (s *Service) StartDefaultResearchTeamMission(ctx context.Context, tc tenancy.TenantContext, in StartResearchTeamMissionInput) (SubmitTeamMissionResult, error) {
	return s.startScenePresetMission(ctx, tc, in, researchPresetSpec(), "research topic is required")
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

	teamID, err := s.ensurePresetTeam(ctx, tc, workspaceID, preset, false)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	wfID, err := s.ensurePresetWorkflow(ctx, tc, preset, teamID, false)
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
		PolicyOverride:     in.Policies,
	})
}

// SyncPresetCatalog reconciles an organization's preset seed rows with the current catalog.
func (s *Service) SyncPresetCatalog(ctx context.Context, tc tenancy.TenantContext, workspaceID string) error {
	if !tc.Role.CanWriteResources() {
		return shared.ErrForbidden
	}
	for _, scene := range []string{"research", "content", "development"} {
		preset := presetSpecFor(scene)
		teamID, err := s.ensurePresetTeam(ctx, tc, workspaceID, preset, true)
		if err != nil {
			return err
		}
		if _, err := s.ensurePresetWorkflow(ctx, tc, preset, teamID, true); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ensurePresetTeam(ctx context.Context, tc tenancy.TenantContext, workspaceID string, preset scenePreset, repair bool) (string, error) {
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
		agt, err := s.resolvePresetAgent(ctx, tc, d, roleText, agentSeedKey, known.RoleNames[d.Key], now, repair)
		if err != nil {
			return "", err
		}
		agentIDs[d.Key] = agt.ID
		members = append(members, domtm.MemberSpec{
			AgentID:        agt.ID,
			Responsibility: d.Responsibility,
			Enabled:        true,
		})
	}
	leadID := agentIDs["planner"]
	if leadID == "" && len(members) > 0 {
		leadID = members[0].AgentID
	}

	ensureLead := func(tm domtm.Team) (string, error) {
		if tm.LeadAgentID == leadID && leadID != "" && presetMembersEqual(tm.MembersJSON, members) {
			return tm.ID, nil
		}
		if _, err := s.UpdateTeam(ctx, tc, tm.ID, UpdateTeamInput{LeadAgentID: leadID, Members: members}); err != nil {
			return "", err
		}
		return tm.ID, nil
	}

	if tm, ok, err := s.teams.FindBySeedKey(ctx, tc, teamSeedKey); err != nil {
		return "", err
	} else if ok {
		if !repair {
			return tm.ID, nil
		}
		return ensureLead(tm)
	}
	if tm, ok, err := s.teams.StampSeedKeyByNames(ctx, tc, teamSeedKey, known.TeamNames); err != nil {
		return "", err
	} else if ok {
		if !repair {
			return tm.ID, nil
		}
		return ensureLead(tm)
	}
	tm, err := s.CreateTeam(ctx, tc, CreateTeamInput{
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

func (s *Service) resolvePresetAgent(ctx context.Context, tc tenancy.TenantContext, d presetRole, roleText localization.PresetRoleText, agentSeedKey string, knownNames []string, now time.Time, repair bool) (domagt.Agent, error) {
	desired := domagt.PresetPolicies(d.AllowedTools, domagt.Policies{})
	polRaw, err := encodeJSONField(desired)
	if err != nil {
		return domagt.Agent{}, err
	}
	sync := func(agt domagt.Agent) (domagt.Agent, error) {
		var cur domagt.Policies
		_ = json.Unmarshal([]byte(agt.PoliciesJSON), &cur)
		if cur.MaxDurationSec == desired.MaxDurationSec && cur.MaxTokens == desired.MaxTokens &&
			cur.MaxIterations == desired.MaxIterations && cur.MaxToolCalls == desired.MaxToolCalls &&
			len(cur.AllowedTools) == len(desired.AllowedTools) && agt.Instructions == d.Instructions {
			return agt, nil
		}
		agt.PoliciesJSON = polRaw
		agt.Instructions = d.Instructions
		agt.UpdatedAt = now.UTC()
		if err := s.agents.Update(ctx, tc, agt); err != nil {
			return domagt.Agent{}, err
		}
		return agt, nil
	}
	if agt, ok, err := s.agents.FindBySeedKey(ctx, tc, agentSeedKey); err != nil {
		return domagt.Agent{}, err
	} else if ok {
		if repair {
			return sync(agt)
		}
		return agt, nil
	}
	if agt, ok, err := s.agents.StampSeedKeyByNames(ctx, tc, agentSeedKey, knownNames); err != nil {
		return domagt.Agent{}, err
	} else if ok {
		if repair {
			return sync(agt)
		}
		return agt, nil
	}

	capsRaw, err := encodeJSONField([]string{d.Responsibility})
	if err != nil {
		return domagt.Agent{}, err
	}
	createdAt := now.UTC()
	agt := domagt.Agent{
		ID:               shared.NewID(shared.PrefixAgent),
		OrganizationID:   tc.OrganizationID,
		Name:             roleText.Name,
		Description:      roleText.Description,
		Instructions:     d.Instructions,
		ModelName:        "default",
		CapabilitiesJSON: capsRaw,
		PoliciesJSON:     polRaw,
		SeedKey:          agentSeedKey,
		Status:           domagt.StatusActive,
		CreatedAt:        createdAt,
		UpdatedAt:        createdAt,
	}
	if err := s.agents.Create(ctx, tc, agt); err != nil {
		return domagt.Agent{}, err
	}
	return agt, nil
}

func presetMembersEqual(membersJSON string, want []domtm.MemberSpec) bool {
	var current []domtm.MemberSpec
	if err := json.Unmarshal([]byte(membersJSON), &current); err != nil || len(current) != len(want) {
		return false
	}
	for i := range want {
		if current[i].AgentID != want[i].AgentID || current[i].Responsibility != want[i].Responsibility || current[i].Enabled != want[i].Enabled {
			return false
		}
	}
	return true
}

func presetTeamStages(teamID, role string) []domwf.StageSpec {
	if role == "" {
		role = domwf.RoleOther
	}
	return []domwf.StageSpec{
		{Name: "team", Required: true, ExecutorKind: domwf.ExecutorTeam, TeamID: teamID, StageRole: role},
		{Name: "human_approval", Required: true, RequiresApproval: true, StageRole: domwf.RoleReview},
	}
}

func presetStageRole(scene string) string {
	switch scene {
	case "content":
		return domwf.RoleWriting
	case "development":
		return domwf.RoleDevelop
	default:
		return domwf.RoleReport
	}
}

func (s *Service) ensurePresetWorkflow(ctx context.Context, tc tenancy.TenantContext, preset scenePreset, teamID string, repair bool) (string, error) {
	locale := tenancy.ResolveLocale(tc.UserLocale)
	text := localization.PresetTextFor(locale, preset.SceneType)
	known := localization.PresetKnownNamesFor(preset.SceneType)
	seedKey := localization.PresetWorkflowSeedKey(preset.SceneType)

	stages := presetTeamStages(teamID, presetStageRole(preset.SceneType))
	ensurePinned := func(wf domwf.Template) (string, error) {
		var existing []domwf.StageSpec
		if err := json.Unmarshal([]byte(wf.StagesJSON), &existing); err == nil {
			for _, st := range existing {
				if st.ExecutorKind == domwf.ExecutorTeam && st.TeamID == teamID {
					return wf.ID, nil
				}
			}
		}
		if _, err := s.UpdateWorkflowTemplate(ctx, tc, wf.ID, UpdateWorkflowInput{Stages: stages}); err != nil {
			return "", err
		}
		return wf.ID, nil
	}
	if wf, ok, err := s.wfTemplates.FindBySeedKey(ctx, tc, seedKey); err != nil {
		return "", err
	} else if ok {
		if !repair {
			return wf.ID, nil
		}
		return ensurePinned(wf)
	}
	if wf, ok, err := s.wfTemplates.StampSeedKeyByNames(ctx, tc, seedKey, known.WorkflowNames); err != nil {
		return "", err
	} else if ok {
		if !repair {
			return wf.ID, nil
		}
		return ensurePinned(wf)
	}
	tpl, err := s.CreateWorkflowTemplate(ctx, tc, CreateWorkflowInput{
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
