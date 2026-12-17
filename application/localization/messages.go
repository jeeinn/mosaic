package localization

import (
	"fmt"

	"mosaic/domain/tenancy"
)

var zhCNMessages = map[string]string{
	"api.ok":                                  "ok",
	"api.accepted":                            "accepted",
	"api.invalid_json":                        "请求 JSON 格式无效。",
	"api.invalid_body":                        "无法读取请求体。",
	"api.auth_required":                       "需要登录后才能继续。",
	"api.session_failed":                      "无法建立登录会话。",
	"api.logout_failed":                       "退出登录失败。",
	"api.organization_required":               "缺少组织 ID。",
	"api.workspace_not_found":                 "工作区内不存在该工作区。",
	"api.artifact_read_failed":                "读取交付物失败。",
	"api.idempotency_mismatch":                "幂等键对应了不同的请求内容。",
	"api.idempotency_key_conflict":            "幂等键被用于不同的请求内容。",
	"api.resource_not_found":                  "资源不存在。",
	"api.internal_error":                      "服务器内部错误。",
	"api.forbidden":                           "权限不足。",
	"api.cross_tenant_denied":                 "禁止跨租户访问。",
	"api.invalid_locale":                      "不支持的语言设置。",
	"error.invalid_argument":                  "请求参数无效。",
	"error.workflow_push_not_prepared":        "这个工作流没有勾选「审批通过后推送」。",
	"error.email_already_registered":          "该邮箱已注册，请直接登录。",
	"error.invalid_credentials":               "邮箱或密码不正确。",
	"error.model_probe_failed":                "探测失败，请手动填写模型名称。",
	"error.model_probe_need_secret":           "请先选择已保存的凭据。",
	"error.secret_in_use":                     "这条凭据仍被模型提供商或其他配置使用，请先解除引用后再删除。",
	"error.model_provider_in_use":             "仍有智能体绑定这个提供商，请先改绑后再删除。",
	"error.invalid_state_transition":          "当前状态不允许此操作。",
	"error.state_conflict":                    "操作与当前状态冲突，请刷新后重试。",
	"error.unauthorized":                      "需要登录后才能继续。",
	"error.forbidden":                         "权限不足。",
	"error.cross_tenant":                      "禁止跨租户访问。",
	"error.not_found":                         "资源不存在。",
	"error.idempotency_conflict":              "幂等键对应了不同的请求内容。",
	"error.quota_exceeded":                    "已达到配额限制。",
	"error.integrity_violation":               "完整性校验失败。",
	"error.dag_invalid":                       "任务计划无效。",
	"error.workflow_duplicate_stage_name":     "阶段名称「%s」重复，请为每个阶段使用唯一名称。",
	"error.workflow_multiple_approval_stages": "当前仅支持一个人工审批节点，检测到 %d 个。中间需要暂停时，请使用阶段的「暂停后继续」并在暂停点修订或继续。",
	"error.workflow_approval_must_be_last":    "人工审批节点必须放在流程最后一位。",
	"error.workflow_depends_on_approval":      "阶段「%s」不能依赖人工审批阶段「%s」，请改为依赖它之前的执行阶段。",
	"error.workflow_unknown_dependency":       "阶段「%s」依赖了不存在的阶段「%s」。",
	"error.project_delete_default":            "默认项目不能删除，请改为归档。",
	"error.project_delete_non_empty":          "项目仍有 %d 项关联内容（任务/文档/产物/仓库），请改为归档。",
	"error.artifact_no_project":               "交付物没有所属项目。",
	"error.artifact_empty":                    "交付物内容为空。",
	"error.artifact_too_large":                "交付物大小 %d 字节，超过 %d 字节上限。",
	"error.artifact_not_utf8":                 "交付物不是有效的 UTF-8 文本。",
}

var enUSMessages = map[string]string{
	"api.ok":                                  "ok",
	"api.accepted":                            "accepted",
	"api.invalid_json":                        "Invalid JSON payload.",
	"api.invalid_body":                        "Failed to read request body.",
	"api.auth_required":                       "Authentication required.",
	"api.session_failed":                      "Failed to establish session.",
	"api.logout_failed":                       "Logout failed.",
	"api.organization_required":               "organization_id is required.",
	"api.workspace_not_found":                 "Workspace not found in organization.",
	"api.artifact_read_failed":                "Failed to read artifact.",
	"api.idempotency_mismatch":                "Idempotency key payload mismatch.",
	"api.idempotency_key_conflict":            "Idempotency key reused with different payload.",
	"api.resource_not_found":                  "Resource not found.",
	"api.internal_error":                      "Internal server error.",
	"api.forbidden":                           "Insufficient permissions.",
	"api.cross_tenant_denied":                 "Cross-tenant access denied.",
	"api.invalid_locale":                      "Unsupported locale.",
	"error.invalid_argument":                  "Invalid request parameters.",
	"error.workflow_push_not_prepared":        "This workflow did not enable push after approval.",
	"error.email_already_registered":          "This email is already registered. Log in instead.",
	"error.invalid_credentials":               "Incorrect email or password.",
	"error.model_probe_failed":                "Could not list models. Type the model name instead.",
	"error.model_probe_need_secret":           "Choose a saved credential first.",
	"error.secret_in_use":                     "This credential is still used by a model provider or another setting. Remove that reference before deleting it.",
	"error.model_provider_in_use":             "An agent still uses this provider. Reassign the agent before deleting it.",
	"error.invalid_state_transition":          "This action is not allowed in the current state.",
	"error.state_conflict":                    "The action conflicts with the current state; refresh and try again.",
	"error.unauthorized":                      "Authentication required.",
	"error.forbidden":                         "Insufficient permissions.",
	"error.cross_tenant":                      "Cross-tenant access denied.",
	"error.not_found":                         "Resource not found.",
	"error.idempotency_conflict":              "Idempotency key payload mismatch.",
	"error.quota_exceeded":                    "Quota limit reached.",
	"error.integrity_violation":               "Integrity verification failed.",
	"error.dag_invalid":                       "Invalid mission plan.",
	"error.workflow_duplicate_stage_name":     "Stage name %q is duplicated. Use a unique name for each stage.",
	"error.workflow_multiple_approval_stages": "Only one human approval stage is supported, found %d. Use pause-after-stage for intermediate pauses and continue or revise there.",
	"error.workflow_approval_must_be_last":    "The human approval stage must be the last stage.",
	"error.workflow_depends_on_approval":      "Stage %q cannot depend on the human approval stage %q; depend on an earlier executable stage instead.",
	"error.workflow_unknown_dependency":       "Stage %q depends on a stage that does not exist: %q.",
	"error.project_delete_default":            "The default project cannot be deleted (archive it instead).",
	"error.project_delete_non_empty":          "Project still has %d references (missions/documents/artifacts/repos), archive it instead.",
	"error.artifact_no_project":               "Artifact has no project.",
	"error.artifact_empty":                    "Artifact content is empty.",
	"error.artifact_too_large":                "Artifact is %d bytes, over the %d limit.",
	"error.artifact_not_utf8":                 "Artifact is not valid UTF-8 text.",
}

// Message resolves a backend message key for locale, falling back to zh-CN and then the key.
func Message(locale, key string, args ...any) string {
	text, ok := messageTable(locale)[key]
	if !ok {
		text, ok = zhCNMessages[key]
		if !ok {
			return key
		}
	}
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}

func messageTable(locale string) map[string]string {
	if tenancy.ResolveLocale(locale) == LocaleEnUS {
		return enUSMessages
	}
	return zhCNMessages
}

// AppTitle returns the localized document title for the root HTML template.
func AppTitle(locale string) string {
	if tenancy.ResolveLocale(locale) == LocaleEnUS {
		return "Mosaic — AI Collaboration Platform"
	}
	return "Mosaic — AI 协作平台"
}
