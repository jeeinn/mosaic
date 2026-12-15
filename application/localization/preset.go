package localization

import "mosaic/domain/tenancy"

const SeedKeyDefaultWorkflow = "bootstrap:default_research_flow"

// PresetRoleText is the localized display metadata of one preset role.
type PresetRoleText struct {
	Name        string
	Description string
}

// PresetText is the localized display metadata of a scene preset.
type PresetText struct {
	TeamName            string
	TeamDescription     string
	WorkflowName        string
	WorkflowDescription string
	AgentNote           string
	Roles               map[string]PresetRoleText
}

// PresetKnownNames lists system-known names per preset for seed_key stamping.
type PresetKnownNames struct {
	TeamNames     []string
	WorkflowNames []string
	RoleNames     map[string][]string
}

var presetTexts = map[string]map[string]PresetText{
	"research": {
		LocaleZhCN: {
			TeamName:            "Mosaic 调研智能体团队（5 个智能体）",
			TeamDescription:     "自动创建的调研智能体团队（Demo A：5 个智能体，覆盖规划、调研、分析、撰写、评审）。",
			WorkflowName:        "调研 5 智能体 + 人工确认",
			WorkflowDescription: "规划 → 调研 → 分析 → 报告 → 评审 → 人工确认",
			AgentNote:           "预设 Demo A ",
			Roles: map[string]PresetRoleText{
				"planner":    {Name: "调研规划智能体", Description: "预设 Demo A 调研规划智能体。"},
				"researcher": {Name: "调研执行智能体", Description: "预设 Demo A 调研执行智能体。"},
				"analyst":    {Name: "调研分析智能体", Description: "预设 Demo A 调研分析智能体。"},
				"writer":     {Name: "调研撰写智能体", Description: "预设 Demo A 调研撰写智能体。"},
				"reviewer":   {Name: "调研评审智能体", Description: "预设 Demo A 调研评审智能体。"},
			},
		},
		LocaleEnUS: {
			TeamName:            "Mosaic Research Team (5 Agents)",
			TeamDescription:     "Auto-provisioned 5-Agent Research Team for Demo A (Planner, Researcher, Analyst, Writer, Reviewer).",
			WorkflowName:        "Research 5-Agent + Human Approval",
			WorkflowDescription: "Planning -> Research -> Analysis -> Report -> Review -> Human Approval",
			AgentNote:           "Preset Demo A ",
			Roles: map[string]PresetRoleText{
				"planner":    {Name: "Research Planner", Description: "Preset Demo A planning agent."},
				"researcher": {Name: "Research Researcher", Description: "Preset Demo A research agent."},
				"analyst":    {Name: "Research Analyst", Description: "Preset Demo A analysis agent."},
				"writer":     {Name: "Research Writer", Description: "Preset Demo A report agent."},
				"reviewer":   {Name: "Research Reviewer", Description: "Preset Demo A review agent."},
			},
		},
	},
	"content": {
		LocaleZhCN: {
			TeamName:            "Mosaic 内容智能体团队（5 个智能体）",
			TeamDescription:     "自动创建的内容智能体团队（5 个智能体：规划、调研、撰写、编辑、评审）。",
			WorkflowName:        "内容 5 智能体 + 人工确认",
			WorkflowDescription: "规划 → 调研 → 撰写 → 编辑 → 评审 → 人工确认",
			AgentNote:           "预设 Content ",
			Roles: map[string]PresetRoleText{
				"planner":    {Name: "内容规划智能体", Description: "预设 Content 内容规划智能体。"},
				"researcher": {Name: "内容调研智能体", Description: "预设 Content 内容调研智能体。"},
				"writer":     {Name: "内容撰写智能体", Description: "预设 Content 内容撰写智能体。"},
				"editor":     {Name: "内容编辑智能体", Description: "预设 Content 内容编辑智能体。"},
				"reviewer":   {Name: "内容评审智能体", Description: "预设 Content 内容评审智能体。"},
			},
		},
		LocaleEnUS: {
			TeamName:            "Mosaic Content Team (5 Agents)",
			TeamDescription:     "Auto-provisioned 5-Agent Content Team (Planner, Researcher, Writer, Editor, Reviewer).",
			WorkflowName:        "Content 5-Agent + Human Approval",
			WorkflowDescription: "Planning -> Research -> Writing -> Editing -> Review -> Human Approval",
			AgentNote:           "Preset Content ",
			Roles: map[string]PresetRoleText{
				"planner":    {Name: "Content Planner", Description: "Preset Content planning agent."},
				"researcher": {Name: "Content Researcher", Description: "Preset Content research agent."},
				"writer":     {Name: "Content Writer", Description: "Preset Content writing agent."},
				"editor":     {Name: "Content Editor", Description: "Preset Content editing agent."},
				"reviewer":   {Name: "Content Reviewer", Description: "Preset Content review agent."},
			},
		},
	},
	"development": {
		LocaleZhCN: {
			TeamName:            "Mosaic 研发智能体团队（4 个智能体 + 沙箱）",
			TeamDescription:     "自动创建的研发智能体团队（规划、开发、测试、评审），支持只读克隆、本地补丁与白名单 sandbox.test.run。",
			WorkflowName:        "研发 4 智能体 + 人工确认",
			WorkflowDescription: "规划 → 开发 → 测试 → 评审 → 人工确认",
			AgentNote:           "预设 Development ",
			Roles: map[string]PresetRoleText{
				"planner":   {Name: "研发规划智能体", Description: "预设 Development 研发规划智能体。"},
				"developer": {Name: "研发开发智能体", Description: "预设 Development 研发开发智能体。"},
				"tester":    {Name: "研发测试智能体", Description: "预设 Development 研发测试智能体。"},
				"reviewer":  {Name: "研发评审智能体", Description: "预设 Development 研发评审智能体。"},
			},
		},
		LocaleEnUS: {
			TeamName:            "Mosaic Development Team (4 Agents + Sandbox)",
			TeamDescription:     "Auto-provisioned Development Team (Planner, Developer, Tester, Reviewer). Read-only clone, local patch, and whitelisted sandbox.test.run.",
			WorkflowName:        "Development 4-Agent + Human Approval",
			WorkflowDescription: "Planning -> Develop -> Test -> Review -> Human Approval",
			AgentNote:           "Preset Development ",
			Roles: map[string]PresetRoleText{
				"planner":   {Name: "Development Planner", Description: "Preset Development planning agent."},
				"developer": {Name: "Development Developer", Description: "Preset Development develop agent."},
				"tester":    {Name: "Development Tester", Description: "Preset Development test agent."},
				"reviewer":  {Name: "Development Reviewer", Description: "Preset Development review agent."},
			},
		},
	},
}

// PresetTextFor returns localized preset metadata; unknown scenes or locales fall back to zh-CN.
func PresetTextFor(locale, scene string) PresetText {
	byLocale, ok := presetTexts[scene]
	if !ok {
		return PresetText{}
	}
	loc := tenancy.ResolveLocale(locale)
	if text, ok := byLocale[loc]; ok {
		return text
	}
	return byLocale[LocaleZhCN]
}

// PresetKnownNames collects the system-known names across supported locales for stamping.
func PresetKnownNamesFor(scene string) PresetKnownNames {
	byLocale, ok := presetTexts[scene]
	if !ok {
		return PresetKnownNames{}
	}
	out := PresetKnownNames{RoleNames: map[string][]string{}}
	seenTeam := map[string]bool{}
	seenWorkflow := map[string]bool{}
	seenRole := map[string]map[string]bool{}
	for _, loc := range []string{LocaleEnUS, LocaleZhCN} {
		text, ok := byLocale[loc]
		if !ok {
			continue
		}
		if !seenTeam[text.TeamName] {
			seenTeam[text.TeamName] = true
			out.TeamNames = append(out.TeamNames, text.TeamName)
		}
		if !seenWorkflow[text.WorkflowName] {
			seenWorkflow[text.WorkflowName] = true
			out.WorkflowNames = append(out.WorkflowNames, text.WorkflowName)
		}
		for key, role := range text.Roles {
			if seenRole[key] == nil {
				seenRole[key] = map[string]bool{}
			}
			if !seenRole[key][role.Name] {
				seenRole[key][role.Name] = true
				out.RoleNames[key] = append(out.RoleNames[key], role.Name)
			}
		}
	}
	return out
}

func PresetTeamSeedKey(scene string) string     { return "preset:" + scene + ":team" }
func PresetWorkflowSeedKey(scene string) string { return "preset:" + scene + ":workflow" }
func PresetAgentSeedKey(scene, roleKey string) string {
	return "preset:" + scene + ":agent:" + roleKey
}
