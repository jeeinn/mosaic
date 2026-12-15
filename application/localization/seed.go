package localization

const (
	LocaleZhCN    = "zh-CN"
	LocaleEnUS    = "en-US"
	DefaultLocale = LocaleZhCN
)

// SeedText holds the copy auto-provisioned with a new account. Only zh-CN is shipped in
// stage 1; stage 2A adds en-US and selects by the user's stored locale.
type SeedText struct {
	OrganizationSuffix  string
	WorkspaceName       string
	ProjectName         string
	ProjectDescription  string
	AgentName           string
	AgentDescription    string
	TeamName            string
	TeamDescription     string
	WorkflowName        string
	WorkflowDescription string
}

var zhCNSeedText = SeedText{
	OrganizationSuffix:  "的组织",
	WorkspaceName:       "默认工作区",
	ProjectName:         "默认调研项目",
	ProjectDescription:  "自动创建，用于零配置调研与快速提问。",
	AgentName:           "默认调研智能体",
	AgentDescription:    "自动创建，用于快速提问和调研任务。",
	TeamName:            "默认调研团队",
	TeamDescription:     "自动创建的默认团队。",
	WorkflowName:        "默认调研流程",
	WorkflowDescription: "自动创建的零配置流程：规划 → 调研 → 报告 → 人工确认。",
}

// SeedTextFor returns the auto-provision seed copy for locale. Unsupported or empty locales
// fall back to zh-CN.
func SeedTextFor(locale string) SeedText {
	switch locale {
	case LocaleEnUS:
		// en-US copy lands in stage 2A; until then fall back to the default locale.
		return zhCNSeedText
	default:
		return zhCNSeedText
	}
}

// OrganizationName builds the default organization name for the given user and locale.
func OrganizationName(locale, userName string) string {
	return userName + SeedTextFor(locale).OrganizationSuffix
}
