package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
	"mosaic/providers/vcs"
)

func developmentPreset() scenePreset {
	return scenePreset{
		TeamName:        "Mosaic Development Team (4 Agents + Sandbox)",
		TeamDescription: "Auto-provisioned Development Team (Planner, Developer, Tester, Reviewer). Read-only clone, local patch, and whitelisted sandbox.test.run.",
		WorkflowName:    "Development 4-Agent + Human Approval",
		WorkflowDesc:    "Planning -> Develop -> Test -> Review -> Human Approval",
		AgentNote:       "Preset Development ",
		Roles: []presetRole{
			{
				Name:           "Development Planner",
				Responsibility: "planning",
				Instructions:   "Break the change request into a small patch plan. Do not push, open a pull request, or request write credentials.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Name:           "Development Developer",
				Responsibility: "develop",
				Instructions:   "After the read-only clone listing, write a unified diff and a short change note. Save it with artifact.markdown.create as change.patch. Do not push or modify the remote.",
				AllowedTools:   []string{"project.read", "artifact.markdown.create"},
			},
			{
				Name:           "Development Tester",
				Responsibility: "test",
				Instructions:   "In the durable read-only clone directory, run sandbox.test.run with a whitelisted command (go test ./..., go vet ./..., npm test, or pytest). Summarize exit_code and timed_out. Do not push or open a shell.",
				AllowedTools:   []string{"project.read", "sandbox.test.run"},
			},
			{
				Name:           "Development Reviewer",
				Responsibility: "review",
				Instructions:   "Check the patch is local-only and ready for the user to download, apply, test, and push themselves.",
				AllowedTools:   []string{"project.read"},
			},
		},
		Stages: []domwf.StageSpec{
			{Name: "planning", Required: true},
			{Name: "develop", Required: true},
			{Name: "test", Required: true},
			{Name: "review", Required: true},
			{Name: "human_approval", Required: true, RequiresApproval: true},
		},
	}
}

// StartDefaultDevelopmentTeamMission implements PRD.md AC-12c / Demo B.
// The web request only records the public repository URL. The worker clones it during the develop stage.
func (s *Service) StartDefaultDevelopmentTeamMission(ctx context.Context, tc tenancy.TenantContext, in StartPresetMissionInput) (SubmitTeamMissionResult, error) {
	task := strings.TrimSpace(in.Topic)
	if i := strings.Index(task, "\n"); i >= 0 {
		task = strings.TrimSpace(task[:i])
	}
	if task == "" {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: development topic is required", shared.ErrInvalidArgument)
	}
	repo, err := vcs.ValidatePublicRepoURL(in.RepoURL)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	if !tc.Role.CanWriteResources() {
		return SubmitTeamMissionResult{}, shared.ErrForbidden
	}
	workspaceID, err := s.developmentWorkspaceID(ctx, tc)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	projectID, err := s.ensureDevelopmentProject(ctx, tc, workspaceID)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	if _, err := s.tenancy.EnsureProjectRepo(ctx, tc, tenancy.ProjectRepo{
		ID:             shared.NewID(shared.PrefixProjectRepo),
		OrganizationID: tc.OrganizationID,
		ProjectID:      projectID,
		CloneURL:       repo,
		CreatedAt:      s.clock.NowUTC(),
	}); err != nil {
		return SubmitTeamMissionResult{}, err
	}
	in.ProjectID = projectID
	in.Topic = task + "\nrepo: " + repo
	return s.startScenePresetMission(ctx, tc, in, developmentPreset(), "development topic is required")
}

func (s *Service) developmentWorkspaceID(ctx context.Context, tc tenancy.TenantContext) (string, error) {
	if tc.WorkspaceID != "" {
		return tc.WorkspaceID, nil
	}
	boot, ok, err := s.tenancy.FindBootstrapState(ctx, tc.UserID)
	if err != nil {
		return "", err
	}
	if ok && boot.DefaultOrganizationID == tc.OrganizationID && boot.DefaultWorkspaceID != "" {
		return boot.DefaultWorkspaceID, nil
	}
	projs, err := s.tenancy.ListProjects(ctx, tc, "")
	if err != nil || len(projs) == 0 {
		return "", fmt.Errorf("%w: no workspace available in organization", shared.ErrNotFound)
	}
	return projs[0].WorkspaceID, nil
}

func (s *Service) ensureDevelopmentProject(ctx context.Context, tc tenancy.TenantContext, workspaceID string) (string, error) {
	projs, err := s.tenancy.ListProjects(ctx, tc, workspaceID)
	if err != nil {
		return "", err
	}
	for _, proj := range projs {
		if proj.Kind == tenancy.ProjectKindDevelopment {
			return proj.ID, nil
		}
	}
	now := s.clock.NowUTC()
	proj := tenancy.Project{
		ID:             shared.NewID(shared.PrefixProject),
		OrganizationID: tc.OrganizationID,
		WorkspaceID:    workspaceID,
		Kind:           tenancy.ProjectKindDevelopment,
		Name:           "Development",
		Description:    "Read-only repositories and local patches.",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.tenancy.CreateProject(ctx, tc, proj); err != nil {
		return "", err
	}
	return proj.ID, nil
}
