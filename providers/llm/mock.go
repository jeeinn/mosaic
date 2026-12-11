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
	for _, t := range req.Tools {
		if t.Name == "artifact.markdown.create" {
			hasArtifactTool = true
			break
		}
	}

	// M2.5 Research vertical slice: automatically invoke artifact.markdown.create on Turn 1
	// so zero-config users get a real downloadable Markdown report + SHA-256 evidence chain.
	if hasArtifactTool && len(toolOutputs) == 0 && strings.HasPrefix(strings.TrimSpace(userPrompt), "[Research]") {
		topic := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(userPrompt), "[Research]"))
		report := buildMockResearchReport(topic)
		inTok := int64(len(userPrompt)/4 + 48)
		outTok := int64(len(report)/4 + 32)
		return &domrt.ModelResponse{
			Content: "正在生成结构化调研报告并落盘为可验证 Markdown Artifact。",
			ToolCalls: []domrt.ToolCall{
				{
					ID:   "mock_tc_research_report",
					Name: "artifact.markdown.create",
					Arguments: map[string]any{
						"name":    "research-report.md",
						"content": report,
					},
				},
			},
			InputTokens:  inTok,
			OutputTokens: outTok,
			CostMicroUSD: (inTok + outTok) * 2,
			Model:        modelName,
		}, nil
	}

	var b strings.Builder
	if strings.HasPrefix(strings.TrimSpace(userPrompt), "[Research]") {
		topic := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(userPrompt), "[Research]"))
		b.WriteString(fmt.Sprintf("## 调研已完成：%s\n\n", topic))
		b.WriteString("已生成结构化 Markdown 调研报告 Artifact，并写入不可篡改的 SHA-256 证据链。\n\n")
		if len(toolOutputs) > 0 {
			b.WriteString("### 交付产物回执\n")
			for _, out := range toolOutputs {
				b.WriteString(fmt.Sprintf("- `%s`\n", out))
			}
		}
	} else {
		b.WriteString("## Mosaic Quick Answer (Mock Provider)\n\n")
		b.WriteString(fmt.Sprintf("**Goal**: %s\n\n", strings.TrimSpace(userPrompt)))
		if len(toolOutputs) > 0 {
			b.WriteString("### Tool Evidence\n")
			for i, out := range toolOutputs {
				b.WriteString(fmt.Sprintf("- Tool #%d: %s\n", i+1, out))
			}
			b.WriteString("\n")
		}
		b.WriteString("Configured with built-in Mock ModelProvider (configure an OpenAI or Anthropic provider in Settings to call live LLMs).")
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
