package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

func developmentPreset() scenePreset {
	return scenePreset{
		SceneType:       "development",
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
			{Name: "planning", Required: true, StageRole: domwf.RolePlanning},
			{Name: "develop", Required: true, StageRole: domwf.RoleDevelop},
			{Name: "test", Required: true, StageRole: domwf.RoleTest},
			{Name: "review", Required: true, StageRole: domwf.RoleReview},
			{Name: "human_approval", Required: true, RequiresApproval: true},
		},
	}
}

// StartDefaultDevelopmentTeamMission implements PRD.md AC-12c / Demo B.
// Repositories must already be registered on the project (project_repos); bare repo_url is rejected.
func (s *Service) StartDefaultDevelopmentTeamMission(ctx context.Context, tc tenancy.TenantContext, in StartPresetMissionInput) (SubmitTeamMissionResult, error) {
	task := strings.TrimSpace(in.Topic)
	if i := strings.Index(task, "\n"); i >= 0 {
		task = strings.TrimSpace(task[:i])
	}
	if task == "" {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: development topic is required", shared.ErrInvalidArgument)
	}
	if strings.TrimSpace(in.RepoURL) != "" {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: repo_url is no longer accepted; register the repository on the project then pass project_id", shared.ErrInvalidArgument)
	}
	if !tc.Role.CanWriteResources() {
		return SubmitTeamMissionResult{}, shared.ErrForbidden
	}
	projectID := strings.TrimSpace(in.ProjectID)
	if projectID == "" {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: project_id is required", shared.ErrInvalidArgument)
	}
	proj, err := s.tenancy.FindProject(ctx, tc, projectID)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	if proj.Kind != tenancy.ProjectKindDevelopment {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: development missions require project.kind=development", shared.ErrInvalidArgument)
	}
	repos, err := s.tenancy.ListProjectRepos(ctx, tc, projectID)
	if err != nil {
		return SubmitTeamMissionResult{}, err
	}
	if len(repos) == 0 {
		return SubmitTeamMissionResult{}, fmt.Errorf("%w: project has no registered repositories; add one under orchestration/repos", shared.ErrInvalidArgument)
	}
	in.ProjectID = projectID
	// Goal keeps a primary repo hint for humans/logs; clone truth is project_repos (id ASC).
	var b strings.Builder
	b.WriteString(task)
	b.WriteString("\nrepo: ")
	b.WriteString(repos[0].CloneURL)
	if len(repos) > 1 {
		fmt.Fprintf(&b, "\nrepos_count: %d", len(repos))
		for i, r := range repos {
			fmt.Fprintf(&b, "\nrepo_%d: %s", i+1, r.CloneURL)
		}
	}
	in.Topic = b.String()
	return s.startScenePresetMission(ctx, tc, in, developmentPreset(), "development topic is required")
}
