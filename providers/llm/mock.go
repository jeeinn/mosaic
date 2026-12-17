package llm

import (
	"context"
	"fmt"
	"strings"
	"sync"

	domrt "mosaic/domain/runtime"
)

// MockProvider is a deterministic ModelProvider for zero-config local dev and unit/integration tests.
// Optional ScriptedResponses lets tests drive multi-turn Tool Use Loops precisely.
type MockProvider struct {
	mu                sync.Mutex
	ScriptedResponses []*domrt.ModelResponse
	callIndex         int
	Delay             func(ctx context.Context) error
	requests          []domrt.ModelRequest
}

var _ domrt.ModelProvider = (*MockProvider)(nil)

func (m *MockProvider) Name() string { return "mock" }

// LastRequest returns the most recent ModelRequest received by the mock provider.
func (m *MockProvider) LastRequest() (domrt.ModelRequest, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.requests) == 0 {
		return domrt.ModelRequest{}, false
	}
	return m.requests[len(m.requests)-1], true
}

func (m *MockProvider) Generate(ctx context.Context, req domrt.ModelRequest) (*domrt.ModelResponse, error) {
	if m.Delay != nil {
		if err := m.Delay(ctx); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.mu.Lock()
	m.requests = append(m.requests, req)
	if m.callIndex < len(m.ScriptedResponses) {
		resp := m.ScriptedResponses[m.callIndex]
		m.callIndex++
		m.mu.Unlock()
		return resp, nil
	}
	m.mu.Unlock()

	var userPrompt string
	var systemPrompt string
	var toolOutputs []string
	for _, msg := range req.Messages {
		if msg.Role == domrt.RoleUser && userPrompt == "" {
			userPrompt = msg.Content
		}
		if msg.Role == domrt.RoleSystem && systemPrompt == "" {
			systemPrompt = msg.Content
		}
		if msg.Role == domrt.RoleTool {
			toolOutputs = append(toolOutputs, msg.Content)
		}
	}

	modelName := req.Model
	if modelName == "" || modelName == "default" {
		modelName = "mock-mosaic-1"
	}

	hasArtifactTool := false
	hasSandboxTool := false
	for _, t := range req.Tools {
		switch t.Name {
		case "artifact.markdown.create":
			hasArtifactTool = true
		case "sandbox.test.run":
			hasSandboxTool = true
		}
	}

	trimmed := strings.TrimSpace(userPrompt)

	if strings.Contains(trimmed, "TEAM_LEAD_RULING") {
		byResp := map[string]string{}
		executor := ""
		fallback := ""
		for _, line := range strings.Split(trimmed, "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "- id=") {
				continue
			}
			id := ""
			resp := ""
			for _, f := range strings.Fields(strings.TrimPrefix(line, "- ")) {
				if strings.HasPrefix(f, "id=") {
					id = strings.TrimPrefix(f, "id=")
				}
				if strings.HasPrefix(f, "responsibility=") {
					resp = strings.TrimPrefix(f, "responsibility=")
				}
			}
			if id == "" {
				continue
			}
			if fallback == "" {
				fallback = id
			}
			if resp != "" {
				if _, seen := byResp[resp]; !seen {
					byResp[resp] = id
				}
			}
			if resp == "develop" {
				executor = id
			} else if executor == "" && (resp == "test" || resp == "report" || resp == "writing") {
				executor = id
			}
		}
		if executor == "" {
			executor = fallback
		}
		// Development teams execute their delivery roles in order: programmer -> tester -> reviewer.
		var stepIDs []string
		stepDecisions := map[string]string{
			"develop": "按架构师确认的方案完成最小改动并产出 change.patch。",
			"test":    "在只读克隆隔离目录中运行白名单测试命令，汇总退出码与关键日志。",
			"review":  "对照任务目标、补丁与测试结果完成评审并给出明确结论。",
		}
		for _, resp := range []string{"develop", "test", "review"} {
			if id := byResp[resp]; id != "" {
				stepIDs = append(stepIDs, resp)
			}
		}
		var content string
		if len(stepIDs) >= 2 {
			var sb strings.Builder
			fmt.Fprintf(&sb, `{"executor_agent_id":%q,"decision":"按团队成员分工依次完成开发、测试与评审。","steps":[`, byResp[stepIDs[0]])
			for i, resp := range stepIDs {
				if i > 0 {
					sb.WriteString(",")
				}
				fmt.Fprintf(&sb, `{"agent_id":%q,"decision":%q}`, byResp[resp], stepDecisions[resp])
			}
			sb.WriteString(`]}`)
			content = sb.String()
		} else {
			content = fmt.Sprintf(`{"executor_agent_id":%q,"decision":"采纳队员建议并形成本阶段结论。"}`, executor)
		}
		inTok := int64(len(userPrompt)/4 + 24)
		outTok := int64(len(content)/4 + 8)
		return &domrt.ModelResponse{
			Content:      content,
			InputTokens:  inTok,
			OutputTokens: outTok,
			CostMicroUSD: (inTok + outTok) * 2,
			Model:        modelName,
		}, nil
	}
	if strings.Contains(trimmed, "TEAM_LEAD_DISPATCH") {
		content := mockLeadConsult(trimmed)
		inTok := int64(len(userPrompt)/4 + 24)
		outTok := int64(len(content)/4 + 16)
		return &domrt.ModelResponse{
			Content:      content,
			InputTokens:  inTok,
			OutputTokens: outTok,
			CostMicroUSD: (inTok + outTok) * 2,
			Model:        modelName,
		}, nil
	}
	if strings.Contains(trimmed, "TEAM_LEAD_SYNTHESIS") {
		content := "已汇编成员产出，未补充成员未写出的专业内容。"
		inTok := int64(len(userPrompt)/4 + 24)
		outTok := int64(len(content)/4 + 8)
		return &domrt.ModelResponse{
			Content:      content,
			InputTokens:  inTok,
			OutputTokens: outTok,
			CostMicroUSD: (inTok + outTok) * 2,
			Model:        modelName,
		}, nil
	}

	// V1.3-T3: Development Tester invokes whitelisted sandbox.test.run inside the durable clone.
	// The command is picked from the read-only clone listing so out-of-the-box runs work for
	// Go, Node, and Python repositories alike.
	if hasSandboxTool && len(toolOutputs) == 0 && strings.HasPrefix(trimmed, "[Development Test]") {
		inTok := int64(len(userPrompt)/4 + 48)
		command, args := mockSandboxCommand(trimmed)
		return &domrt.ModelResponse{
			Content: fmt.Sprintf("正在隔离目录内执行白名单测试命令（sandbox.test.run：%s）。", mockSandboxCommandLine(command, args)),
			ToolCalls: []domrt.ToolCall{{
				ID:   "mock_tc_sandbox_test",
				Name: "sandbox.test.run",
				Arguments: map[string]any{
					"command": command,
					"args":    args,
				},
			}},
			InputTokens:  inTok,
			OutputTokens: 32,
			CostMicroUSD: (inTok + 32) * 2,
			Model:        modelName,
		}, nil
	}

	// M2.5 Research vertical slice: automatically invoke artifact.markdown.create on Turn 1
	// so zero-config users get a real downloadable Markdown report + SHA-256 evidence chain.
	if hasArtifactTool && len(toolOutputs) == 0 {
		switch {
		case strings.HasPrefix(trimmed, "[Research]"):
			return mockArtifactTurn(modelName, userPrompt, "mock_tc_research_report", "research-report.md", buildMockResearchReport(sceneTopic(trimmed, "[Research]")), "正在生成结构化调研报告并落盘为可验证 Markdown Artifact。"), nil
		case strings.HasPrefix(trimmed, "[Content]"):
			return mockArtifactTurn(modelName, userPrompt, "mock_tc_content_article", "article.md", buildMockContentArticle(sceneTopic(trimmed, "[Content]")), "正在生成文章、标题备选与引用，并落盘为 Markdown Artifact。"), nil
		case strings.HasPrefix(trimmed, "[Development]"):
			return mockArtifactTurn(modelName, userPrompt, "mock_tc_code_patch", "change.patch", buildMockCodePatch(sceneTopic(trimmed, "[Development]")), "正在生成可下载的本地 code patch，不推送远端。"), nil
		}
	}

	var b strings.Builder
	if strings.HasPrefix(trimmed, "[Research]") {
		topic := sceneTopic(userPrompt, "[Research]")
		b.WriteString(fmt.Sprintf("## 调研已完成：%s\n\n", topic))
		b.WriteString("已生成结构化 Markdown 调研报告 Artifact，并写入不可篡改的 SHA-256 证据链。\n")
	} else if strings.HasPrefix(trimmed, "[Content]") {
		topic := sceneTopic(userPrompt, "[Content]")
		b.WriteString(fmt.Sprintf("## 文章已完成：%s\n\n", topic))
		b.WriteString("已生成含标题备选、正文与引用的 Markdown Artifact。\n")
	} else if strings.HasPrefix(trimmed, "[Development Test]") {
		topic := sceneTopic(userPrompt, "[Development Test]")
		b.WriteString(fmt.Sprintf("## 沙箱测试完成：%s\n\n", topic))
		b.WriteString("已在只读克隆隔离目录执行 sandbox.test.run（白名单命令 + 超时强杀）。未推送远端。\n")
	} else if strings.HasPrefix(trimmed, "[Development]") {
		topic := sceneTopic(userPrompt, "[Development]")
		b.WriteString(fmt.Sprintf("## 补丁已生成：%s\n\n", topic))
		b.WriteString("已生成 change.patch。未推送远端。\n")
	} else if strings.Contains(trimmed, "TEAM_MEMBER_ADVICE") {
		b.WriteString(mockTeamAdvice(systemPrompt, userPrompt))
	} else if strings.Contains(trimmed, "TEAM_STAGE_EXECUTE") {
		b.WriteString(mockTeamExecution(userPrompt, systemPrompt))
	} else {
		b.WriteString("## 示例回答（内置 Mock 模型）\n\n")
		b.WriteString(fmt.Sprintf("**目标**：%s\n\n", mockGoalLine(userPrompt)))
		if len(toolOutputs) > 0 {
			b.WriteString("### 工具证据\n")
			for i, out := range toolOutputs {
				b.WriteString(fmt.Sprintf("- 工具 #%d：%s\n", i+1, out))
			}
			b.WriteString("\n")
		}
		b.WriteString("> 以上内容由内置 Mock 模型生成，仅用于验证流程，并非真实模型回答。\n")
		b.WriteString("> 如需真实产出，请在「设置 → 模型与凭据」接入 OpenAI 兼容或 Anthropic 提供商。")
	}

	content := b.String()
	inTok := int64(len(userPrompt)/4 + 24)
	outTok := int64(len(content)/4 + 16)
	return &domrt.ModelResponse{
		Content:      content,
		InputTokens:  inTok,
		OutputTokens: outTok,
		CostMicroUSD: (inTok + outTok) * 2,
		Model:        modelName,
	}, nil
}

func mockLeadConsult(prompt string) string {
	lead := ""
	var ids []string
	for _, line := range strings.Split(prompt, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Lead:") {
			lead = strings.TrimSpace(strings.TrimPrefix(line, "Lead:"))
		}
		if strings.HasPrefix(line, "- id=") {
			id := ""
			fields := strings.Fields(strings.TrimPrefix(line, "- "))
			for _, f := range fields {
				if strings.HasPrefix(f, "id=") {
					id = strings.TrimPrefix(f, "id=")
				}
			}
			if id != "" && id != lead {
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return `{"declined":true,"reason":"no member can take this task"}`
	}
	var b strings.Builder
	b.WriteString(`{"consults":[`)
	for i, id := range ids {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"agent_id":%q,"question":"请就当前目标给出建议"}`, id)
	}
	b.WriteString(`]}`)
	return b.String()
}

func mockLeadDispatch(prompt string) string {
	goal := ""
	lead := ""
	type member struct{ id, resp string }
	var members []member
	for _, line := range strings.Split(prompt, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "Mission goal:"):
			goal = strings.TrimSpace(strings.TrimPrefix(line, "Mission goal:"))
		case strings.HasPrefix(line, "Lead:"):
			lead = strings.TrimSpace(strings.TrimPrefix(line, "Lead:"))
		case strings.HasPrefix(line, "- id="):
			id := ""
			resp := "other"
			fields := strings.Fields(strings.TrimPrefix(line, "- "))
			for _, f := range fields {
				if strings.HasPrefix(f, "id=") {
					id = strings.TrimPrefix(f, "id=")
				}
				if strings.HasPrefix(f, "responsibility=") {
					resp = strings.TrimPrefix(f, "responsibility=")
				}
			}
			if id != "" && id != lead {
				members = append(members, member{id: id, resp: resp})
			}
		}
	}
	if len(members) == 0 {
		return `{"declined":true,"reason":"no member can take this task"}`
	}
	var b strings.Builder
	b.WriteString(`{"nodes":[`)
	for i, m := range members {
		if i > 0 {
			b.WriteString(",")
		}
		role, brief := mockLeadBrief(m.resp, goal)
		dep := ""
		if i > 0 {
			dep = members[i-1].resp
		}
		fmt.Fprintf(&b, `{"key":%q,"title":%q,"agent_id":%q,"depends_on":[%s],"brief":%q,"role":%q}`,
			m.resp, m.resp, m.id, jsonQuoteList(dep), brief, role)
	}
	b.WriteString(`]}`)
	return b.String()
}

func jsonQuoteList(key string) string {
	if key == "" {
		return ""
	}
	return fmt.Sprintf("%q", key)
}

func mockLeadBrief(resp, goal string) (role, brief string) {
	switch resp {
	case "report":
		return "report", "[Research] " + goal
	case "writing", "editing":
		return "writing", "[Content] " + goal
	case "develop":
		return "develop", "[Development] " + goal
	case "test":
		return "test", "[Development Test] " + goal
	case "research", "analysis":
		return "research", resp + ": " + goal
	case "review":
		return "review", "review: " + goal
	default:
		return "other", resp + ": " + goal
	}
}

func sceneTopic(prompt, marker string) string {
	rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(prompt), marker))
	if i := strings.Index(rest, "\n"); i >= 0 {
		rest = rest[:i]
	}
	return strings.TrimSpace(rest)
}

// mockGoalLine extracts the "Mission Goal:" line from a runtime prompt, falling back to the
// first non-marker line, so mock answers never echo raw protocol markers back to the user.
func mockGoalLine(prompt string) string {
	lines := strings.Split(prompt, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Mission Goal:") {
			if v := strings.TrimSpace(strings.TrimPrefix(trimmed, "Mission Goal:")); v != "" {
				return v
			}
		}
		if trimmed == "### Run goal" && i+1 < len(lines) {
			if v := strings.TrimSpace(lines[i+1]); v != "" {
				return v
			}
		}
	}
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "Decision:" {
			for j := i + 1; j < len(lines); j++ {
				if v := strings.TrimSpace(lines[j]); v != "" {
					return v
				}
			}
		}
		if line == "" || strings.HasPrefix(line, "TEAM_") || strings.HasPrefix(line, "#") || strings.HasSuffix(line, ":") {
			continue
		}
		return line
	}
	return ""
}

// mockSandboxCommand picks a whitelisted test command from the read-only clone listing shown in
// the prompt: Go module -> go test ./..., package.json -> npm test, Python project -> pytest.
func mockSandboxCommand(prompt string) (string, []any) {
	files := map[string]bool{}
	for _, line := range strings.Split(prompt, "\n") {
		name := strings.TrimSpace(line)
		name = strings.TrimPrefix(name, "./")
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		if name != "" {
			files[name] = true
		}
	}
	switch {
	case files["go.mod"]:
		return "go", []any{"test", "./..."}
	case files["package.json"]:
		return "npm", []any{"test"}
	case files["pytest.ini"], files["pyproject.toml"], files["setup.py"], files["requirements.txt"]:
		return "pytest", []any{"-q"}
	default:
		return "go", []any{"test", "./..."}
	}
}

func mockSandboxCommandLine(command string, args []any) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, command)
	for _, a := range args {
		parts = append(parts, fmt.Sprint(a))
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// mockTeamAdvice replaces the old "echo the whole prompt" fallback for team member advice
// (e.g. the Development reviewer and non-tool research/content members) with a clean,
// role-aware answer that contains no protocol markers.
func mockTeamAdvice(systemPrompt, prompt string) string {
	topic := mockGoalLine(prompt)
	lowerSystem := strings.ToLower(systemPrompt)
	isReview := strings.Contains(systemPrompt, "评审") || strings.Contains(lowerSystem, "review") || strings.Contains(lowerSystem, "audit")
	isDevReview := isReview && (strings.Contains(systemPrompt, "补丁") || strings.Contains(lowerSystem, "patch"))

	var b strings.Builder
	if isReview {
		b.WriteString("## 评审意见（内置 Mock 模型）\n\n")
	} else {
		b.WriteString("## 队员建议（内置 Mock 模型）\n\n")
	}
	if topic != "" {
		b.WriteString(fmt.Sprintf("**任务目标**：%s\n\n", topic))
	}
	if isDevReview {
		b.WriteString("**结论**：通过（仅用于体验流程）\n\n### 检查项\n")
		b.WriteString("- 变更范围是否最小且与任务目标一致；\n")
		b.WriteString("- 边界条件、错误处理与兼容性是否覆盖；\n")
		b.WriteString("- 测试是否给出实际退出码与关键日志；\n")
		b.WriteString("- 补丁仅保存在本地，可由用户下载后自行应用、验证和推送。\n\n")
	} else if isReview {
		b.WriteString("**结论**：通过（仅用于体验流程）\n\n### 检查项\n")
		b.WriteString("- 结论是否有充分依据、前后信息是否一致；\n")
		b.WriteString("- 交付物是否完整、可直接打开核对；\n")
		b.WriteString("- 遗留风险与待确认事项是否列明。\n\n")
	} else {
		b.WriteString("### 建议要点\n")
		b.WriteString("1. 先明确验收标准与影响范围，再动手实现。\n")
		b.WriteString("2. 核对项目资料与仓库现状，不假设不存在的文件、接口或结论。\n")
		b.WriteString("3. 产出可验证的结果：结论要有依据，交付物要能直接打开核对。\n\n")
	}
	b.WriteString("> 以上内容由内置 Mock 模型生成，仅用于验证流程，并非真实模型回答。\n")
	return b.String()
}

// mockTeamExecution answers non-development team executions (for example a reviewer chosen as
// executor) with a clean stage result instead of echoing the protocol prompt.
func mockTeamExecution(prompt, systemPrompt string) string {
	lowerSystem := strings.ToLower(systemPrompt)
	isReview := strings.Contains(systemPrompt, "评审") || strings.Contains(lowerSystem, "review") || strings.Contains(lowerSystem, "audit")
	if isReview {
		advice := mockTeamAdvice(systemPrompt, prompt)
		return strings.Replace(advice, "## 评审意见（内置 Mock 模型）", "## 阶段执行结果：评审意见（内置 Mock 模型）", 1)
	}
	var b strings.Builder
	b.WriteString("## 阶段执行结果（内置 Mock 模型）\n\n")
	if topic := mockGoalLine(prompt); topic != "" {
		b.WriteString(fmt.Sprintf("**任务目标**：%s\n\n", topic))
	}
	b.WriteString("已基于团队成员的建议完成本阶段任务。\n\n")
	b.WriteString("> 以上内容由内置 Mock 模型生成，仅用于验证流程，并非真实模型回答。\n")
	return b.String()
}

func mockArtifactTurn(modelName, userPrompt, callID, fileName, body, note string) *domrt.ModelResponse {
	inTok := int64(len(userPrompt)/4 + 48)
	outTok := int64(len(body)/4 + 32)
	return &domrt.ModelResponse{
		Content: note,
		ToolCalls: []domrt.ToolCall{
			{
				ID:   callID,
				Name: "artifact.markdown.create",
				Arguments: map[string]any{
					"name":    fileName,
					"content": body,
				},
			},
		},
		InputTokens:  inTok,
		OutputTokens: outTok,
		CostMicroUSD: (inTok + outTok) * 2,
		Model:        modelName,
	}
}

func buildMockContentArticle(topic string) string {
	return fmt.Sprintf(`# %s

## 标题备选

1. %s：给技术读者的一篇短文
2. 如何把「%s」写成可发布的技术文章
3. %s 的三个可核对事实

## 正文

围绕「%s」整理成可直接发布的技术短文：先给结论，再列读者能核对的事实，最后给出可执行的下一步。

## 引用

- 项目内文档检索结果（project.documents.search / project.documents.read）
- 上游 Planner 与 Researcher 阶段输出
`, topic, topic, topic, topic, topic)
}

func buildMockCodePatch(task string) string {
	return fmt.Sprintf(`变更说明

任务：%s
本补丁在只读克隆之后生成。系统不执行仓库自带的测试命令，也不推送远端。请下载 change.patch 后在本地应用，并自行运行测试、自行推送。

diff --git a/mosaic_change_test.go b/mosaic_change_test.go
new file mode 100644
index 0000000..1111111
--- /dev/null
+++ b/mosaic_change_test.go
@@ -0,0 +1,5 @@
+package mosaicchange
+
+func TestChange(t *testing.T) {
+	// %s
+}
`, task, task)
}

func mockResearchKeywords(topic string) []string {
	fields := strings.FieldsFunc(topic, func(r rune) bool {
		switch r {
		case ' ', '\t', '\n', ',', '，', '。', '.', ';', '；', '、', ':', '：', '/', '\\', '|', '(', ')', '（', '）', '[', ']', '「', '」', '《', '》', '?', '？', '!', '！':
			return true
		}
		return false
	})
	stop := map[string]bool{
		"调研": true, "研究": true, "分析": true, "对比": true, "选型": true, "方案": true, "评估": true,
		"关于": true, "如何": true, "什么": true, "怎么": true, "一个": true, "的": true, "和": true, "与": true,
		"research": true, "report": true, "analysis": true, "about": true, "the": true, "and": true, "for": true,
	}
	seen := map[string]bool{}
	var out []string
	for _, f := range fields {
		f = strings.TrimSpace(f)
		key := strings.ToLower(f)
		if f == "" || len([]rune(f)) < 2 || stop[key] || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, f)
		if len(out) == 5 {
			break
		}
	}
	return out
}

func mockKeywordHint(keyword string) string {
	lower := strings.ToLower(keyword)
	switch {
	case strings.Contains(keyword, "首页") || strings.Contains(lower, "home") || strings.Contains(lower, "landing"):
		return "梳理首页的目标受众、首屏核心信息、功能入口与后续转化路径，明确需要展示的关键卖点与验证指标。"
	case strings.Contains(keyword, "数据库") || strings.Contains(lower, "database") || strings.Contains(lower, "sql") || strings.Contains(lower, "存储"):
		return "围绕数据结构、读写模式、一致性要求、迁移成本与备份恢复策略评估可选方案，列出约束与取舍。"
	case strings.Contains(keyword, "架构") || strings.Contains(lower, "architecture"):
		return "明确模块边界、依赖方向、扩展点与非功能约束，识别高风险耦合与演进路径。"
	case strings.Contains(keyword, "性能") || strings.Contains(lower, "performance") || strings.Contains(lower, "延迟"):
		return "定义可量化的性能基线（吞吐、延迟、资源占用），列出瓶颈假设、压测方法与优化优先级。"
	case strings.Contains(keyword, "安全") || strings.Contains(lower, "security") || strings.Contains(lower, "权限"):
		return "梳理身份认证、权限边界、敏感数据与审计要求，列出威胁面与最小防护措施。"
	case strings.Contains(keyword, "接口") || strings.Contains(lower, "api") || strings.Contains(lower, "协议"):
		return "明确输入输出契约、错误码、兼容性与版本演进策略，并补充边界用例。"
	case strings.Contains(keyword, "测试") || strings.Contains(lower, "test") || strings.Contains(lower, "质量"):
		return "确定测试分层（单元、集成、端到端）、关键覆盖路径、验收标准与自动化执行方式。"
	case strings.Contains(keyword, "部署") || strings.Contains(lower, "deploy") || strings.Contains(lower, "运维") || strings.Contains(lower, "发布"):
		return "明确环境划分、发布流程、回滚策略、监控告警与配置管理方式。"
	case strings.Contains(keyword, "mosaic") || strings.Contains(keyword, "项目") || strings.Contains(lower, "project"):
		return "提炼项目定位、目标用户、核心工作流与差异化能力，作为首页介绍与后续内容的主线。"
	default:
		return fmt.Sprintf("围绕「%s」梳理现状、关键约束、可选方案与验收标准，并给出一条可执行的下一步建议。", keyword)
	}
}

func buildMockResearchReport(topic string) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# 调研报告：%s\n\n", topic))
	b.WriteString("> 说明：本报告由内置测试模型生成的占位报告，内容根据任务目标中的关键词自动展开，仅用于验证流程与报告落盘；接入真实模型后会生成正式调研结论。\n\n")
	b.WriteString("## 1. 调研目标与背景\n\n")
	b.WriteString(fmt.Sprintf("围绕「%s」开展结构化拆解，输出可核对的问题清单、对比维度与落地建议。\n\n", topic))

	b.WriteString("## 2. 目标关键词拆解\n\n")
	keywords := mockResearchKeywords(topic)
	if len(keywords) == 0 {
		keywords = []string{topic}
	}
	for i, kw := range keywords {
		fmt.Fprintf(&b, "### 2.%d %s\n\n%s\n\n", i+1, kw, mockKeywordHint(kw))
	}

	b.WriteString("## 3. 核心维度对比\n\n")
	b.WriteString("| 维度 | 轻量方案 | 标准工程方案 | 高可靠方案 |\n|---|---|---|---|\n")
	b.WriteString("| 上手门槛 | 极低（分钟级启动） | 中等（需配置与约束） | 较高（需多阶段编排与治理） |\n")
	b.WriteString("| 可追溯性 | 仅对话日志 | 版本快照 + 基础日志 | 配置/执行双快照 + Append-Only + SHA-256 |\n")
	b.WriteString("| 适用规模 | 个人探索 | 个人开发者 / 小团队 | 团队协同与生产级交付 |\n\n")

	b.WriteString("## 4. 关键结论与推荐\n\n")
	b.WriteString("1. **优先建立单一事实源与版本快照**：避免配置漂移污染历史结果。\n")
	b.WriteString("2. **以受控权限执行工具调用**：通过后端 PolicyEngine 做零信任白名单拦截。\n")
	b.WriteString("3. **交付可独立验证的产物**：报告与执行链均附带 SHA-256 完整性校验，确保结果可信可审计。\n\n")

	b.WriteString("## 5. 参考与溯源说明\n\n")
	b.WriteString("- 本报告由内置测试模型生成的占位报告（Mosaic Mock Provider 自动生成）；在「设置 → 模型与凭据」配置 OpenAI / Anthropic 密钥后可切换真实模型获取正式结论。\n")
	return b.String()
}
