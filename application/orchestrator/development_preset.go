package orchestrator

import (
	"context"
	"fmt"
	"strings"

	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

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
	if _, err := s.tenancy.FindProject(ctx, tc, projectID); err != nil {
		return SubmitTeamMissionResult{}, err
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
	return s.startScenePresetMission(ctx, tc, in, developmentPresetSpec(), "development topic is required")
}
