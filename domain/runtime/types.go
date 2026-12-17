package runtime

import (
	"context"
	"io"
	"time"

	"mosaic/domain/agent"
	"mosaic/domain/tenancy"
)

// --- Orthogonal Provider Interfaces (ARCHITECTURE.md §4.3 & §6.2) ---

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

type ToolCall struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type Message struct {
	Role       Role       `json:"role"`
	Content    string     `json:"content"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolName   string     `json:"tool_name,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

type ToolSpec struct {
	Name               string         `json:"name"`
	Description        string         `json:"description"`
	InputSchema        map[string]any `json:"input_schema"`
	RequiredFields     []string       `json:"required_fields,omitempty"`
	RequiredPermission string         `json:"required_permission"`
	Timeout            time.Duration  `json:"timeout"`
	HasSideEffect      bool           `json:"has_side_effect"`
	RequiresApproval   bool           `json:"requires_approval"`
}

type ModelRequest struct {
	Model     string     `json:"model"`
	Messages  []Message  `json:"messages"`
	Tools     []ToolSpec `json:"tools,omitempty"`
	MaxTokens int        `json:"max_tokens,omitempty"`
}

type ModelResponse struct {
	Content      string     `json:"content"`
	ToolCalls    []ToolCall `json:"tool_calls,omitempty"`
	InputTokens  int64      `json:"input_tokens"`
	OutputTokens int64      `json:"output_tokens"`
	CostMicroUSD int64      `json:"cost_micro_usd"`
	Model        string     `json:"model"`
}

// ModelProvider abstracts LLM generation (Provider 1 of 4).
type ModelProvider interface {
	Name() string
	Generate(ctx context.Context, req ModelRequest) (*ModelResponse, error)
}

// ExecutionHarness is an external agent process boundary (Provider 2 of 4).
// NativeRuntime is the only implementation. No OpenCode, Codex, or Claude Code process is started.
type ExecutionHarness interface {
	Name() string
	Execute(ctx context.Context, input ExecutionInput) (*ExecutionResult, error)
}

// ToolProvider supplies tools for one run (Provider 3 of 4).
// Built-in tools are the default; V1.3 adds providers/mcp (HTTP JSON-RPC), not an in-process MCP SDK.
type ToolProvider interface {
	Name() string
	BuildForRun(workspaceID, projectID, missionRunID, executionID, missionTitle string) []Tool
}

// VCSProvider is read-only repository access (Provider 4 of 4).
// Push, pull requests, and deploy keys are outside this interface.
type VCSProvider interface {
	Name() string
	ReadOnlyListing(ctx context.Context, goal string) (string, error)
}

// Tool is a single executable tool registered in ToolRegistry.
type Tool interface {
	Spec() ToolSpec
	Execute(ctx context.Context, tc tenancy.TenantContext, args map[string]any) (string, error)
}

// ArtifactStorage abstracts binary/text artifact persistence (ARCHITECTURE.md §6.2).
type ArtifactStorage interface {
	Put(ctx context.Context, key string, data io.Reader) (sha256Hex string, size int64, err error)
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// --- AgentRuntime Contract (ARCHITECTURE.md §4.1) ---

type ToolCallRecord struct {
	CallID     string         `json:"call_id"`
	ToolName   string         `json:"tool_name"`
	Arguments  map[string]any `json:"arguments"`
	Allowed    bool           `json:"allowed"`
	Output     string         `json:"output,omitempty"`
	Error      string         `json:"error,omitempty"`
	DurationMS int64          `json:"duration_ms"`
}

type ExecutionInput struct {
	ExecutionID  string
	MissionRunID string
	ProjectID    string
	WorkspaceID  string
	Tenant       tenancy.TenantContext
	Instructions string
	UserPrompt   string
	ModelName    string
	Policies     agent.Policies
	Provider     ModelProvider
	Tools        []Tool
}

type ExecutionResult struct {
	OutputText   string           `json:"output_text"`
	ToolCalls    []ToolCallRecord `json:"tool_calls"`
	InputTokens  int64            `json:"input_tokens"`
	OutputTokens int64            `json:"output_tokens"`
	CostMicroUSD int64            `json:"cost_micro_usd"`
	Iterations   int              `json:"iterations"`
	ModelName    string           `json:"model_name"`
	ProviderName string           `json:"provider_name"`
	TimedOut     bool             `json:"timed_out"`
	Cancelled    bool             `json:"cancelled"`
}

type AgentRuntime interface {
	Execute(ctx context.Context, input ExecutionInput) (*ExecutionResult, error)
	Cancel(ctx context.Context, executionID string) error
}
