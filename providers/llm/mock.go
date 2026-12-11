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

	var b strings.Builder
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
