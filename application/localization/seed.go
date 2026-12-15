package localization

import (
	"mosaic/domain/tenancy"
)

const (
	LocaleZhCN    = tenancy.LocaleZhCN
	LocaleEnUS    = tenancy.LocaleEnUS
	DefaultLocale = tenancy.DefaultLocale
)

// SeedText holds the copy auto-provisioned with a new account.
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
	TeamName:            "默认调研智能体团队",
	TeamDescription:     "自动创建的默认智能体团队。",
	WorkflowName:        "默认调研流程",
	WorkflowDescription: "自动创建的零配置流程：规划 → 调研 → 报告 → 人工确认。",
}

var enUSSeedText = SeedText{
	OrganizationSuffix:  "'s Organization",
	WorkspaceName:       "Default Workspace",
	ProjectName:         "Default Research Project",
	ProjectDescription:  "Auto-provisioned project for zero-config Research and Quick Ask.",
	AgentName:           "Default Research Agent",
	AgentDescription:    "Auto-provisioned default agent for Quick Ask and Research missions.",
	TeamName:            "Default Research Team",
	TeamDescription:     "Auto-provisioned default team.",
	WorkflowName:        "Default Research Flow",
	WorkflowDescription: "Auto-provisioned zero-config flow: planning -> research -> report -> human approval.",
}

// SeedTextFor returns the auto-provision seed copy for locale. Unsupported or empty locales
// fall back to zh-CN.
func SeedTextFor(locale string) SeedText {
	if tenancy.ResolveLocale(locale) == LocaleEnUS {
		return enUSSeedText
	}
	return zhCNSeedText
}

// OrganizationName builds the default organization name for the given user and locale.
func OrganizationName(locale, userName string) string {
	return userName + SeedTextFor(locale).OrganizationSuffix
}

// DefaultWorkflowKnownNames returns the system default workflow names across supported locales,
// used to stamp seed_key onto legacy rows without renaming them.
func DefaultWorkflowKnownNames() []string {
	return []string{
		enUSSeedText.WorkflowName,
		zhCNSeedText.WorkflowName,
	}
}
