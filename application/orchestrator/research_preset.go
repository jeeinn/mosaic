package orchestrator

import (
	"context"
	"fmt"
	"strings"

	domagt "mosaic/domain/agent"
	"mosaic/domain/shared"
	domtm "mosaic/domain/team"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

type StartResearchTeamMissionInput struct {
	Topic           string
	ProjectID       string
	ModelProviderID string
}

// StartDefaultResearchTeamMission implements PRD.md Demo A (Stage 2):
// Zero-config 5-Agent Research Team (Planner -> Researcher -> Analyst -> Writer -> Reviewer -> Human Approval).
// Idempotently ensures the 5 specialized agents, team, and workflow template exist for the active organization.
func (s *Service) StartDefaultResearchTeamMission(ctx context.Context, tc tenancy.TenantContext, in StartResearchTeamMissionInput) (SubmitTeamMissionResult, error) {
	if !tc.Role.CanWriteResources() {
		return SubmitTeamMissionResult{}, shared.ErrForbidden
	}
	topic := strings.TrimSpace(in.Topic)
	if topic == "" {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: research topic is required", shared.ErrInvalidArgument)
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

	// Ensure 5-Agent Research Team exists in organization
	const teamName = "Mosaic Research Team (5 Agents)"
	teamID, err := s.ensurePresetResearchTeam(ctx, tc, workspaceID, teamName)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}

	// Ensure 6-Stage Research WorkflowTemplate (with Human Approval final gate) exists
	const wfName = "Research 5-Agent + Human Approval"
	wfID, err := s.ensurePresetResearchWorkflow(ctx, tc, wfName)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}

	return s.SubmitTeamMission(ctx, tc, SubmitTeamMissionInput{
		ProjectID:          projectID,
		TeamID:             teamID,
		WorkflowTemplateID: wfID,
		Goal:               topic,
		ModelProviderID:    in.ModelProviderID,
	})
}

func (s *Service) ensurePresetResearchTeam(ctx context.Context, tc tenancy.TenantContext, workspaceID, teamName string) (string, error) {
	teams, err := s.teams.List(ctx, tc)
	if err != nil {
		return "", err
	}
	for _, t := range teams {
		if t.Name == teamName {
			return t.ID, nil
		}
	}

	existingAgents, err := s.agents.List(ctx, tc)
	if err != nil {
		return "", err
	}
	agentByName := make(map[string]domagt.Agent, len(existingAgents))
	for _, a := range existingAgents {
		agentByName[a.Name] = a
	}

	type roleDef struct {
		Name           string
		Responsibility string
		Instructions   string
		AllowedTools   []string
	}
	defs := []roleDef{
		{
			Name:           "Research Planner",
			Responsibility: "planning",
			Instructions:   "Break down the research objective into clear dimensions, evaluation criteria, and information gaps.",
			AllowedTools:   []string{"project.read"},
		},
		{
			Name:           "Research Researcher",
			Responsibility: "research",
			Instructions:   "Gather factual evidence, architecture details, and comparisons relevant to the research objective.",
			AllowedTools:   []string{"project.read"},
		},
		{
			Name:           "Research Analyst",
			Responsibility: "analysis",
			Instructions:   "Synthesize collected evidence, highlight trade-offs, risks, and quantitative/qualitative comparisons.",
			AllowedTools:   []string{"project.read"},
		},
		{
			Name:           "Research Writer",
			Responsibility: "report",
			Instructions:   "Write a thorough Markdown technical selection report and save it via artifact.markdown.create.",
			AllowedTools:   []string{"project.read", "artifact.markdown.create"},
		},
		{
			Name:           "Research Reviewer",
			Responsibility: "review",
			Instructions:   "Audit completeness, factual consistency, citations, and executive readiness before Human Approval.",
			AllowedTools:   []string{"project.read"},
		},
	}

	now := s.clock.NowUTC()
	members := make([]domtm.MemberSpec, 0, len(defs))
	for _, d := range defs {
		agt, ok := agentByName[d.Name]
		if !ok {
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
			agt = domagt.Agent{
				ID:               agentID,
				OrganizationID:   tc.OrganizationID,
				Name:             d.Name,
				Description:      "Preset Demo A " + d.Responsibility + " agent.",
				CurrentVersionID: verID,
				CreatedAt:        now,
				UpdatedAt:        now,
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
				CreatedAt:        now,
			}
			if err := s.agents.CreateWithVersion(ctx, tc, agt, ver); err != nil {
				return "", err
			}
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
		Name:        teamName,
		Description: "Auto-provisioned 5-Agent Research Team for Demo A (Planner, Researcher, Analyst, Writer, Reviewer).",
		Members:     members,
	})
	if err != nil {
		return "", err
	}
	return tm.ID, nil
}

func (s *Service) ensurePresetResearchWorkflow(ctx context.Context, tc tenancy.TenantContext, wfName string) (string, error) {
	list, err := s.wfTemplates.List(ctx, tc)
	if err != nil {
		return "", err
	}
	for _, w := range list {
		if w.Name == wfName {
			return w.ID, nil
		}
	}
	tpl, _, err := s.CreateWorkflowTemplate(ctx, tc, CreateWorkflowInput{
		Name:        wfName,
		Description: "Planning -> Research -> Analysis -> Report -> Review -> Human Approval",
		Stages: []domwf.StageSpec{
			{Name: "planning", Required: true},
			{Name: "research", Required: true},
			{Name: "analysis", Required: true},
			{Name: "report", Required: true},
			{Name: "review", Required: true},
			{Name: "human_approval", Required: true, RequiresApproval: true},
		},
	})
	if err != nil {
		return "", err
	}
	return tpl.ID, nil
}
