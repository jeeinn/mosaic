package orchestrator

import (
	"context"

	"mosaic/domain/tenancy"
	domwf "mosaic/domain/workflow"
)

func contentPreset() scenePreset {
	return scenePreset{
		SceneType:       "content",
		TeamName:        "Mosaic Content Team (5 Agents)",
		TeamDescription: "Auto-provisioned 5-Agent Content Team (Planner, Researcher, Writer, Editor, Reviewer).",
		WorkflowName:    "Content 5-Agent + Human Approval",
		WorkflowDesc:    "Planning -> Research -> Writing -> Editing -> Review -> Human Approval",
		AgentNote:       "Preset Content ",
		Roles: []presetRole{
			{
				Name:           "Content Planner",
				Responsibility: "planning",
				Instructions:   "Turn the content brief into an outline: audience, angle, section plan, and the claims that need sources.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Name:           "Content Researcher",
				Responsibility: "research",
				Instructions:   "Collect source material and quotable facts for the article. Do not invent citations.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Name:           "Content Writer",
				Responsibility: "writing",
				Instructions:   "Write the article as Markdown and save it with artifact.markdown.create. File name must be article.md. Include three sections: 标题备选 (at least 3 titles), 正文, and 引用.",
				AllowedTools:   []string{"project.read", "artifact.markdown.create"},
			},
			{
				Name:           "Content Editor",
				Responsibility: "editing",
				Instructions:   "Edit for clarity, tone, and structure. Confirm the draft has title options, a body, and citations.",
				AllowedTools:   []string{"project.read"},
			},
			{
				Name:           "Content Reviewer",
				Responsibility: "review",
				Instructions:   "Check the article is publishable and the citations match the body before Human Approval.",
				AllowedTools:   []string{"project.read"},
			},
		},
		Stages: []domwf.StageSpec{
			{Name: "planning", Required: true, StageRole: domwf.RolePlanning},
			{Name: "research", Required: true, StageRole: domwf.RoleResearch},
			{Name: "writing", Required: true, StageRole: domwf.RoleWriting},
			{Name: "editing", Required: true, StageRole: domwf.RoleWriting},
			{Name: "review", Required: true, StageRole: domwf.RoleReview},
			{Name: "human_approval", Required: true, RequiresApproval: true},
		},
	}
}

// StartDefaultContentTeamMission implements PRD.md AC-12b:
// Zero-config Content card (Planner -> Researcher -> Writer -> Editor -> Reviewer -> Human Approval).
func (s *Service) StartDefaultContentTeamMission(ctx context.Context, tc tenancy.TenantContext, in StartPresetMissionInput) (SubmitTeamMissionResult, error) {
	return s.startScenePresetMission(ctx, tc, in, contentPreset(), "content topic is required")
}
