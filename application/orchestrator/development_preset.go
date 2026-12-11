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
		TeamName:        "Mosaic Development Team (4 Agents)",
		TeamDescription: "Auto-provisioned Development Team (Planner, Developer, Tester, Reviewer). Read-only clone and local patch only.",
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
				Instructions:   "Review whether the patch includes a test hunk. Do not execute commands from the cloned repository.",
				AllowedTools:   []string{"project.read"},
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
	in.Topic = task + "\nrepo: " + repo
	return s.startScenePresetMission(ctx, tc, in, developmentPreset(), "development topic is required")
}
