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
}

var _ domrt.ModelProvider = (*MockProvider)(nil)

func (m *MockProvider) Name() string { return "mock" }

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
	if m.callIndex < len(m.ScriptedResponses) {
		resp := m.ScriptedResponses[m.callIndex]
		m.callIndex++
		m.mu.Unlock()
		return resp, nil
	}
	m.mu.Unlock()

	var userPrompt string
	var toolOutputs []string
	for _, msg := range req.Messages {
		if msg.Role == domrt.RoleUser && userPrompt == "" {
			userPrompt = msg.Content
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

	if strings.Contains(trimmed, "TEAM_LEAD_DISPATCH") {
		content := mockLeadDispatch(trimmed)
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
	if hasSandboxTool && len(toolOutputs) == 0 && strings.HasPrefix(trimmed, "[Development Test]") {
		inTok := int64(len(userPrompt)/4 + 48)
		return &domrt.ModelResponse{
			Content: "正在隔离目录内执行白名单测试命令（sandbox.test.run）。",
			ToolCalls: []domrt.ToolCall{{
				ID:   "mock_tc_sandbox_test",
				Name: "sandbox.test.run",
				Arguments: map[string]any{
					"command": "go",
					"args":    []any{"test", "./..."},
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
		b.WriteString("已生成结构化 Markdown 调研报告 Artifact，并写入不可篡改的 SHA-256 证据链。\n\n")
		if len(toolOutputs) > 0 {
			b.WriteString("### 交付产物回执\n")
			for _, out := range toolOutputs {
				b.WriteString(fmt.Sprintf("- `%s`\n", out))
			}
		}
	} else if strings.HasPrefix(trimmed, "[Content]") {
		topic := sceneTopic(userPrompt, "[Content]")
		b.WriteString(fmt.Sprintf("## 文章已完成：%s\n\n", topic))
		b.WriteString("已生成含标题备选、正文与引用的 Markdown Artifact。\n\n")
		if len(toolOutputs) > 0 {
			b.WriteString("### 交付产物回执\n")
			for _, out := range toolOutputs {
				b.WriteString(fmt.Sprintf("- `%s`\n", out))
			}
		}
	} else if strings.HasPrefix(trimmed, "[Development Test]") {
		topic := sceneTopic(userPrompt, "[Development Test]")
		b.WriteString(fmt.Sprintf("## 沙箱测试完成：%s\n\n", topic))
		b.WriteString("已在只读克隆隔离目录执行 sandbox.test.run（白名单命令 + 超时强杀）。未推送远端。\n\n")
		if len(toolOutputs) > 0 {
			b.WriteString("### 测试输出回执\n")
			for _, out := range toolOutputs {
				b.WriteString(fmt.Sprintf("- `%s`\n", out))
			}
		}
	} else if strings.HasPrefix(trimmed, "[Development]") {
		topic := sceneTopic(userPrompt, "[Development]")
		b.WriteString(fmt.Sprintf("## 补丁已生成：%s\n\n", topic))
		b.WriteString("已生成 change.patch。未推送远端。\n\n")
		if len(toolOutputs) > 0 {
			b.WriteString("### 交付产物回执\n")
			for _, out := range toolOutputs {
				b.WriteString(fmt.Sprintf("- `%s`\n", out))
			}
		}
	} else {
		b.WriteString("## 示例回答（内置 Mock 模型）\n\n")
		b.WriteString(fmt.Sprintf("**目标**：%s\n\n", strings.TrimSpace(userPrompt)))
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

func buildMockResearchReport(topic string) string {
	return fmt.Sprintf(`# 调研报告：%s

## 1. 调研目标与背景

围绕「%s」开展结构化对比分析，输出可执行选型建议与落地检查清单。

## 2. 核心维度对比

| 维度 | 轻量方案 | 标准工程方案 | 高可靠方案 |
|---|---|---|---|
| 上手门槛 | 极低（分钟级启动） | 中等（需配置与约束） | 较高（需多阶段编排与治理） |
| 可追溯性 | 仅对话日志 | 版本快照 + 基础日志 | 配置/执行双快照 + Append-Only + SHA-256 |
| 适用规模 | 个人探索 | 个人开发者 / 小团队 | 团队协同与生产级交付 |

## 3. 关键结论与推荐

1. **优先建立单一事实源与版本快照**：避免配置漂移污染历史结果。
2. **以受控权限执行工具调用**：通过后端 PolicyEngine 做零信任白名单拦截。
3. **交付可独立验证的产物**：报告与执行链均附带 SHA-256 完整性校验，确保结果可信可审计。

## 4. 参考与溯源说明

- 本报告由 Mosaic M2.5 单 Agent Research 垂直切片自动生成（当前使用内置 Mock Provider；在设置中配置 OpenAI / Anthropic 密钥后即可切换真实模型）。
`, topic, topic)
}
