package loop_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mosaic/domain/agent"
	domrt "mosaic/domain/runtime"
	"mosaic/domain/tenancy"
	"mosaic/providers/llm"
	"mosaic/runtime/loop"
	"mosaic/runtime/policy"
	"mosaic/runtime/tools"
)

type spyTool struct {
	name     string
	perm     string
	executed bool
}

func (s *spyTool) Spec() domrt.ToolSpec {
	return domrt.ToolSpec{
		Name:               s.name,
		Description:        "test spy tool",
		RequiredFields:     []string{"arg"},
		RequiredPermission: s.perm,
		Timeout:            5 * time.Second,
		InputSchema:        map[string]any{"type": "object"},
	}
}

func (s *spyTool) Execute(_ context.Context, _ tenancy.TenantContext, args map[string]any) (string, error) {
	s.executed = true
	return "spy-ok:" + args["arg"].(string), nil
}

func TestNativeRuntimeToolUseLoopAC03AndPolicyBlockAC02(t *testing.T) {
	allowedTool := &spyTool{name: "echo.allowed", perm: "echo.allowed"}
	forbiddenTool := &spyTool{name: "danger.forbidden", perm: "danger.forbidden"}

	mock := &llm.MockProvider{
		ScriptedResponses: []*domrt.ModelResponse{
			{
				// Turn 1: model attempts BOTH an allowed tool and a forbidden tool
				ToolCalls: []domrt.ToolCall{
					{ID: "tc_1", Name: "echo.allowed", Arguments: map[string]any{"arg": "hello"}},
					{ID: "tc_2", Name: "danger.forbidden", Arguments: map[string]any{"arg": "rm -rf"}},
				},
				InputTokens:  50,
				OutputTokens: 20,
				CostMicroUSD: 100,
			},
			{
				// Turn 2: final answer
				Content:      "Completed safely using echo.allowed.",
				InputTokens:  80,
				OutputTokens: 30,
				CostMicroUSD: 150,
			},
		},
	}

	rt := loop.NewNativeRuntime(policy.NewEngine())
	res, err := rt.Execute(context.Background(), domrt.ExecutionInput{
		ExecutionID:  "exe_test_1",
		Tenant:       tenancy.TenantContext{OrganizationID: "org_1", UserID: "usr_1"},
		Instructions: "Test agent",
		UserPrompt:   "Run tools",
		ModelName:    "mock-1",
		Policies: agent.Policies{
			AllowedTools:   []string{"echo.allowed"},
			MaxIterations:  5,
			MaxTokens:      1000,
			MaxDurationSec: 10,
			MaxToolCalls:   5,
		},
		Provider: mock,
		Tools:    []domrt.Tool{allowedTool, forbiddenTool},
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !allowedTool.executed {
		t.Fatalf("expected allowedTool to execute")
	}
	if forbiddenTool.executed {
		t.Fatalf("AC-02 VIOLATION: forbiddenTool MUST NOT execute")
	}
	if len(res.ToolCalls) != 2 || !res.ToolCalls[0].Allowed || res.ToolCalls[1].Allowed {
		t.Fatalf("unexpected tool call records: %+v", res.ToolCalls)
	}
	if res.OutputText != "Completed safely using echo.allowed." || res.InputTokens != 130 || res.OutputTokens != 50 {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestNativeRuntimeGuardrailsMaxIterationsTokensTimeoutAndCancel(t *testing.T) {
	rt := loop.NewNativeRuntime(policy.NewEngine())
	echo := &spyTool{name: "echo", perm: "echo"}

	// 1. MaxIterations exceeded
	infiniteCalls := &llm.MockProvider{
		ScriptedResponses: []*domrt.ModelResponse{
			{ToolCalls: []domrt.ToolCall{{ID: "1", Name: "echo", Arguments: map[string]any{"arg": "a"}}}, InputTokens: 10, OutputTokens: 10},
			{ToolCalls: []domrt.ToolCall{{ID: "2", Name: "echo", Arguments: map[string]any{"arg": "b"}}}, InputTokens: 10, OutputTokens: 10},
			{ToolCalls: []domrt.ToolCall{{ID: "3", Name: "echo", Arguments: map[string]any{"arg": "c"}}}, InputTokens: 10, OutputTokens: 10},
		},
	}
	_, err := rt.Execute(context.Background(), domrt.ExecutionInput{
		ExecutionID: "exe_iter",
		Policies:    agent.Policies{AllowedTools: []string{"echo"}, MaxIterations: 2, MaxTokens: 1000, MaxDurationSec: 10, MaxToolCalls: 10},
		Provider:    infiniteCalls,
		Tools:       []domrt.Tool{echo},
	})
	if !errors.Is(err, loop.ErrMaxIterationsExceeded) {
		t.Fatalf("expected ErrMaxIterationsExceeded, got %v", err)
	}

	// 1b. MaxToolCalls exceeded (deterministic guardrail covering the preset default budget)
	echo37 := &llm.MockProvider{
		ScriptedResponses: []*domrt.ModelResponse{
			{ToolCalls: []domrt.ToolCall{{ID: "1", Name: "echo", Arguments: map[string]any{"arg": "a"}}}, InputTokens: 5, OutputTokens: 5},
			{ToolCalls: []domrt.ToolCall{{ID: "2", Name: "echo", Arguments: map[string]any{"arg": "b"}}}, InputTokens: 5, OutputTokens: 5},
			{ToolCalls: []domrt.ToolCall{{ID: "3", Name: "echo", Arguments: map[string]any{"arg": "c"}}}, InputTokens: 5, OutputTokens: 5},
		},
	}
	_, err = rt.Execute(context.Background(), domrt.ExecutionInput{
		ExecutionID: "exe_tool_calls",
		Policies:    agent.Policies{AllowedTools: []string{"echo"}, MaxIterations: 10, MaxTokens: 1000, MaxDurationSec: 10, MaxToolCalls: 2},
		Provider:    echo37,
		Tools:       []domrt.Tool{echo},
	})
	if !errors.Is(err, loop.ErrMaxToolCallsExceeded) {
		t.Fatalf("expected ErrMaxToolCallsExceeded, got %v", err)
	}
	for i, p := range []agent.Policies{agent.PresetDefaults()} {
		if p.MaxToolCalls != 32 || p.MaxIterations != 24 || p.MaxDurationSec != 300 || p.MaxTokens != 64000 {
			t.Fatalf("preset #%d default budget drifted: %+v", i, p)
		}
	}

	// 2. MaxTokens exceeded
	heavyMock := &llm.MockProvider{
		ScriptedResponses: []*domrt.ModelResponse{{Content: "big", InputTokens: 500, OutputTokens: 600}},
	}
	_, err = rt.Execute(context.Background(), domrt.ExecutionInput{
		ExecutionID: "exe_tok",
		Policies:    agent.Policies{MaxIterations: 3, MaxTokens: 1000, MaxDurationSec: 10},
		Provider:    heavyMock,
	})
	if !errors.Is(err, loop.ErrMaxTokensExceeded) {
		t.Fatalf("expected ErrMaxTokensExceeded, got %v", err)
	}

	// 3. Timeout & Cancel
	slowMock := &llm.MockProvider{
		Delay: func(ctx context.Context) error {
			select {
			case <-time.After(3 * time.Second):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}
	res, err := rt.Execute(context.Background(), domrt.ExecutionInput{
		ExecutionID: "exe_timeout",
		Policies:    agent.Policies{MaxIterations: 2, MaxTokens: 1000, MaxDurationSec: 1},
		Provider:    slowMock,
	})
	if err == nil || !res.TimedOut {
		t.Fatalf("expected timeout, got err=%v res=%+v", err, res)
	}

	// 4. SSRF guard on built-in http.get tool
	httpTool := tools.HTTPGetTool{}
	_, ssrfErr := httpTool.Execute(context.Background(), tenancy.TenantContext{}, map[string]any{"url": "http://127.0.0.1:8000/secret"})
	if ssrfErr == nil || !strings.Contains(ssrfErr.Error(), "blocked") {
		t.Fatalf("expected SSRF block for 127.0.0.1, got: %v", ssrfErr)
	}
}
