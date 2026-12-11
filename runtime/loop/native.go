package loop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	domrt "mosaic/domain/runtime"
	"mosaic/runtime/policy"
	"mosaic/runtime/tools"
)

var (
	ErrMaxIterationsExceeded = errors.New("runtime: max iterations exceeded")
	ErrMaxTokensExceeded     = errors.New("runtime: max token budget exceeded")
	ErrMaxToolCallsExceeded  = errors.New("runtime: max tool calls exceeded")
)

// NativeRuntime implements Mosaic's built-in Agent Tool Use Loop with hard safety guardrails
// (SSOT: ARCHITECTURE.md §4.1 & §4.2, AC-02, AC-03).
type NativeRuntime struct {
	policy *policy.Engine

	mu      sync.Mutex
	cancels map[string]context.CancelFunc
}

var _ domrt.AgentRuntime = (*NativeRuntime)(nil)
var _ domrt.ExecutionHarness = (*NativeRuntime)(nil)

func (r *NativeRuntime) Name() string { return "native" }

func NewNativeRuntime(pol *policy.Engine) *NativeRuntime {
	if pol == nil {
		pol = policy.NewEngine()
	}
	return &NativeRuntime{
		policy:  pol,
		cancels: make(map[string]context.CancelFunc),
	}
}

func (r *NativeRuntime) Cancel(_ context.Context, executionID string) error {
	r.mu.Lock()
	cancel, ok := r.cancels[executionID]
	r.mu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
	return nil
}

func (r *NativeRuntime) Execute(ctx context.Context, input domrt.ExecutionInput) (*domrt.ExecutionResult, error) {
	if input.Provider == nil {
		return nil, errors.New("runtime: model provider is required")
	}

	policies := input.Policies.WithDefaults()
	execCtx, cancel := context.WithTimeout(ctx, time.Duration(policies.MaxDurationSec)*time.Second)
	defer cancel()

	if input.ExecutionID != "" {
		r.mu.Lock()
		r.cancels[input.ExecutionID] = cancel
		r.mu.Unlock()
		defer func() {
			r.mu.Lock()
			delete(r.cancels, input.ExecutionID)
			r.mu.Unlock()
		}()
	}

	reg := tools.NewRegistry(input.Tools...)
	// Only advertise tools allowed by backend PolicyEngine to the model;
	// PolicyEngine ALSO re-validates every emitted ToolCall in case the model hallucinates or tries to bypass.
	var advertisedSpecs []domrt.ToolSpec
	for _, spec := range reg.Specs() {
		if err := r.policy.Authorize(policies, spec, map[string]any{}); !errors.Is(err, policy.ErrToolNotAllowed) && !errors.Is(err, policy.ErrApprovalRequired) {
			advertisedSpecs = append(advertisedSpecs, spec)
		}
	}

	messages := []domrt.Message{
		{Role: domrt.RoleSystem, Content: input.Instructions},
		{Role: domrt.RoleUser, Content: input.UserPrompt},
	}

	res := &domrt.ExecutionResult{
		ProviderName: input.Provider.Name(),
		ModelName:    input.ModelName,
		ToolCalls:    []domrt.ToolCallRecord{},
	}

	toolCallCount := 0
	for iter := 1; iter <= policies.MaxIterations; iter++ {
		if err := execCtx.Err(); err != nil {
			res.TimedOut = errors.Is(err, context.DeadlineExceeded)
			res.Cancelled = errors.Is(err, context.Canceled)
			return res, err
		}
		res.Iterations = iter

		modelResp, err := input.Provider.Generate(execCtx, domrt.ModelRequest{
			Model:     input.ModelName,
			Messages:  messages,
			Tools:     advertisedSpecs,
			MaxTokens: policies.MaxTokens,
		})
		if err != nil {
			res.TimedOut = errors.Is(err, context.DeadlineExceeded) || errors.Is(execCtx.Err(), context.DeadlineExceeded)
			res.Cancelled = errors.Is(err, context.Canceled) || errors.Is(execCtx.Err(), context.Canceled)
			return res, err
		}

		res.InputTokens += modelResp.InputTokens
		res.OutputTokens += modelResp.OutputTokens
		res.CostMicroUSD += modelResp.CostMicroUSD
		if modelResp.Model != "" {
			res.ModelName = modelResp.Model
		}

		if res.InputTokens+res.OutputTokens > int64(policies.MaxTokens) {
			return res, fmt.Errorf("%w: used %d > limit %d", ErrMaxTokensExceeded, res.InputTokens+res.OutputTokens, policies.MaxTokens)
		}

		// Final answer path
		if len(modelResp.ToolCalls) == 0 {
			res.OutputText = modelResp.Content
			return res, nil
		}

		messages = append(messages, domrt.Message{
			Role:      domrt.RoleAssistant,
			Content:   modelResp.Content,
			ToolCalls: modelResp.ToolCalls,
		})

		for _, tc := range modelResp.ToolCalls {
			toolCallCount++
			if toolCallCount > policies.MaxToolCalls {
				return res, fmt.Errorf("%w: limit %d", ErrMaxToolCallsExceeded, policies.MaxToolCalls)
			}

			t0 := time.Now()
			toolImpl, exists := reg.Get(tc.Name)
			if !exists {
				rec := domrt.ToolCallRecord{
					CallID:     tc.ID,
					ToolName:   tc.Name,
					Arguments:  tc.Arguments,
					Allowed:    false,
					Error:      fmt.Sprintf("tool %q not registered", tc.Name),
					DurationMS: time.Since(t0).Milliseconds(),
				}
				res.ToolCalls = append(res.ToolCalls, rec)
				messages = append(messages, domrt.Message{
					Role:       domrt.RoleTool,
					ToolCallID: tc.ID,
					ToolName:   tc.Name,
					Content:    "ERROR: " + rec.Error,
				})
				continue
			}

			spec := toolImpl.Spec()
			if err := r.policy.Authorize(policies, spec, tc.Arguments); err != nil {
				rec := domrt.ToolCallRecord{
					CallID:     tc.ID,
					ToolName:   tc.Name,
					Arguments:  tc.Arguments,
					Allowed:    false,
					Error:      err.Error(),
					DurationMS: time.Since(t0).Milliseconds(),
				}
				res.ToolCalls = append(res.ToolCalls, rec)
				messages = append(messages, domrt.Message{
					Role:       domrt.RoleTool,
					ToolCallID: tc.ID,
					ToolName:   tc.Name,
					Content:    "PERMISSION_DENIED: " + err.Error(),
				})
				continue
			}

			toolTimeout := spec.Timeout
			if toolTimeout <= 0 {
				toolTimeout = 15 * time.Second
			}
			toolCtx, toolCancel := context.WithTimeout(execCtx, toolTimeout)
			out, execErr := toolImpl.Execute(toolCtx, input.Tenant, tc.Arguments)
			toolCancel()

			rec := domrt.ToolCallRecord{
				CallID:     tc.ID,
				ToolName:   tc.Name,
				Arguments:  tc.Arguments,
				Allowed:    true,
				Output:     out,
				DurationMS: time.Since(t0).Milliseconds(),
			}
			toolMsg := out
			if execErr != nil {
				rec.Error = execErr.Error()
				toolMsg = "TOOL_ERROR: " + execErr.Error()
			}
			res.ToolCalls = append(res.ToolCalls, rec)
			messages = append(messages, domrt.Message{
				Role:       domrt.RoleTool,
				ToolCallID: tc.ID,
				ToolName:   tc.Name,
				Content:    toolMsg,
			})
		}
	}

	return res, fmt.Errorf("%w: limit %d", ErrMaxIterationsExceeded, policies.MaxIterations)
}
