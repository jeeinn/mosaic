package orchestrator

import (
	"context"

	"mosaic/domain/tenancy"
)

func contentPreset() scenePreset {
	return scenePreset{
		SceneType: "content",
		Roles: []presetRole{
			{
				Key:            "planner",
				Responsibility: "planning",
				Instructions:   "You are the team lead. Assign research, writing, editing, and review only to members who fit. Do not write the article yourself. Decline when the roster cannot do the work.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Key:            "researcher",
				Responsibility: "research",
				Instructions:   "Collect source material and quotable facts for the article. Do not invent citations.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Key:            "writer",
				Responsibility: "writing",
				Instructions:   "Write the article as Markdown and save it with artifact.markdown.create. File name must be article.md. Include three sections: 标题备选 (at least 3 titles), 正文, and 引用.",
				AllowedTools:   []string{"project.read", "artifact.markdown.create"},
			},
			{
				Key:            "editor",
				Responsibility: "editing",
				Instructions:   "Edit for clarity, tone, and structure. Confirm the draft has title options, a body, and citations.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Key:            "reviewer",
				Responsibility: "review",
				Instructions:   "Check the article is publishable and the citations match the body before Human Approval.",
				AllowedTools:   []string{"project.read"},
			},
		},
	}
}

// StartDefaultContentTeamMission implements PRD.md AC-12b:
// Zero-config Content card (Planner -> Researcher -> Writer -> Editor -> Reviewer -> Human Approval).
func (s *Service) StartDefaultContentTeamMission(ctx context.Context, tc tenancy.TenantContext, in StartPresetMissionInput) (SubmitTeamMissionResult, error) {
	return s.startScenePresetMission(ctx, tc, in, contentPreset(), "content topic is required")
}
