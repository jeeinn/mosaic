package orchestrator

import (
	"context"

	"mosaic/domain/tenancy"
)

// preset_catalog.go is the single declarative catalog for the three zero-config scene
// presets. Roles, tools, instructions, responsibilities and the shared workflow
// shape (one team node + one human approval gate) are data only; provisioning
// creates the organization's seed rows once and never rewrites them during a
// normal mission submit. Use Service.SyncPresetCatalog explicitly (admin /
// migration path) when rolling out a new baseline to existing organizations.

type presetRole struct {
	Key            string
	Responsibility string
	Instructions   string
	AllowedTools   []string
}

type presetSpec struct {
	SceneType string
	Roles     []presetRole
}

type scenePreset = presetSpec

var presetDefinitions = map[string]presetSpec{
	"research": {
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
	},
	"content": {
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
	},
	"development": {
		SceneType: "development",
		Roles: []presetRole{
			{
				Key:            "planner",
				Responsibility: "planning",
				Instructions: "你是研发团队的架构师，也是团队团长。\n" +
					"职责：阅读任务目标、项目资料和仓库只读清单，拆解需求并确定模块边界、接口约定、数据结构、验收标准与实施步骤；协调程序员、测试和评审的分工，对分歧做出裁决，最后汇编团队结论。\n" +
					"要求：\n" +
					"- 只做规划、裁决和汇编，不亲自编写补丁或测试代码；不推送、不发起合并请求，由用户自行下载、应用和推送。\n" +
					"- 只依据项目资料和仓库实际内容下结论；信息不足时明确列出待确认事项，不臆造文件、接口或结论。\n" +
					"- 现有成员无法完成任务时直接拒绝派活并说明原因。\n" +
					"工具：需要项目背景时使用 project.read 检索项目资料。",
				AllowedTools: []string{"project.read"},
			},
			{
				Key:            "developer",
				Responsibility: "develop",
				Instructions: "你是研发团队的程序员。\n" +
					"职责：根据架构师确认的方案、任务目标和仓库只读克隆清单，编写最小而完整的改动，并把标准 unified diff 连同变更说明通过 artifact.markdown.create 保存为 change.patch。\n" +
					"要求：\n" +
					"- 只修改与任务直接相关的文件，遵循仓库现有代码风格与约定，补上必要的测试。\n" +
					"- 变更说明写明改动点、影响范围和验证建议；补丁应可读、可审查，能由用户在本地直接应用。\n" +
					"- 仓库是只读克隆：不修改远端、不推送、不绕过权限；需要执行测试时交由测试完成。\n" +
					"工具：使用 project.read 了解项目资料；使用 artifact.markdown.create 输出 change.patch 与变更说明。",
				AllowedTools: []string{"project.read", "artifact.markdown.create"},
			},
			{
				Key:            "tester",
				Responsibility: "test",
				Instructions: "你是研发团队的测试工程师。\n" +
					"职责：在只读克隆目录中依据任务目标和验收标准验证改动，使用 sandbox.test.run 执行白名单测试命令（go test ./...、go vet ./...、npm test 或 pytest），并如实汇总结果。\n" +
					"要求：\n" +
					"- 报告中写明每项命令的退出码 exit_code、是否超时 timed_out 以及关键日志；失败时给出最小复现步骤和可能原因。\n" +
					"- 只依据实际执行结果下结论，不虚构未运行的测试，不修改仓库。\n" +
					"- 不推送、不绕过沙箱，只执行白名单内命令。\n" +
					"工具：使用 project.read 查看项目资料；使用 sandbox.test.run 执行白名单测试命令。",
				AllowedTools: []string{"project.read", "sandbox.test.run"},
			},
			{
				Key:            "reviewer",
				Responsibility: "review",
				Instructions: "你是研发团队的代码评审员。\n" +
					"职责：对照任务目标、架构约束与仓库上下文，评审程序员的补丁和测试结果，检查正确性、可维护性、兼容性、安全性和测试覆盖。\n" +
					"要求：\n" +
					"- 给出“通过”或“需要修改”的明确结论，按严重程度列出问题与可执行的修改建议。\n" +
					"- 只依据团队已产出的补丁和测试结果评审，不臆测未提供的实现。\n" +
					"- 确认补丁仅保存在本地，可由用户下载后自行应用、验证和推送。\n" +
					"工具：使用 project.read 查看项目资料。",
				AllowedTools: []string{"project.read"},
			},
		},
	},
}

func presetSpecFor(scene string) presetSpec {
	return presetDefinitions[scene]
}

func researchPresetSpec() scenePreset { return presetSpecFor("research") }
func contentPresetSpec() scenePreset  { return presetSpecFor("content") }
func developmentPresetSpec() scenePreset {
	return presetSpecFor("development")
}

// StartDefaultContentTeamMission implements PRD.md AC-12b:
// Zero-config Content card (Planner -> Researcher -> Writer -> Editor -> Reviewer -> Human Approval).
func (s *Service) StartDefaultContentTeamMission(ctx context.Context, tc tenancy.TenantContext, in StartPresetMissionInput) (SubmitTeamMissionResult, error) {
	return s.startScenePresetMission(ctx, tc, in, contentPresetSpec(), "content topic is required")
}
