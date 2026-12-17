package agent

import (
	"context"
	"time"

	"mosaic/domain/tenancy"
)

type ProviderType string

const (
	ProviderMock      ProviderType = "mock"
	ProviderOpenAI    ProviderType = "openai"
	ProviderAnthropic ProviderType = "anthropic"
)

func (p ProviderType) IsValid() bool {
	switch p {
	case ProviderMock, ProviderOpenAI, ProviderAnthropic:
		return true
	default:
		return false
	}
}

type ModelProviderConfig struct {
	ID             string
	OrganizationID string
	Name           string
	ProviderType   ProviderType
	BaseURL        string
	DefaultModel   string
	SecretID       string // optional for mock
	IsDefault      bool
	Status         string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// ModelProviderSummaryDTO is the outward whitelist representation (never includes secrets).
type ModelProviderSummaryDTO struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	ProviderType ProviderType `json:"provider_type"`
	BaseURL      string       `json:"base_url,omitempty"`
	DefaultModel string       `json:"default_model"`
	SecretID     string       `json:"secret_id,omitempty"`
	IsDefault    bool         `json:"is_default"`
	Status       string       `json:"status"`
	CreatedAt    string       `json:"created_at"`
}

func (m ModelProviderConfig) ToSummaryDTO() ModelProviderSummaryDTO {
	return ModelProviderSummaryDTO{
		ID:           m.ID,
		Name:         m.Name,
		ProviderType: m.ProviderType,
		BaseURL:      m.BaseURL,
		DefaultModel: m.DefaultModel,
		SecretID:     m.SecretID,
		IsDefault:    m.IsDefault,
		Status:       m.Status,
		CreatedAt:    m.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
	}
}

// Policies defines actual backend-enforced permissions and runtime guardrails (ARCHITECTURE.md §4.2).
type Policies struct {
	AllowedTools   []string `json:"allowed_tools"`
	MaxIterations  int      `json:"max_iterations"`
	MaxTokens      int      `json:"max_tokens"`
	MaxDurationSec int      `json:"max_duration_sec"`
	MaxToolCalls   int      `json:"max_tool_calls"`
}

func (p Policies) WithDefaults() Policies {
	out := p
	if out.MaxIterations <= 0 {
		out.MaxIterations = 8
	}
	if out.MaxTokens <= 0 {
		out.MaxTokens = 16000
	}
	if out.MaxDurationSec <= 0 {
		out.MaxDurationSec = 60
	}
	if out.MaxToolCalls <= 0 {
		out.MaxToolCalls = 12
	}
	return out
}

const (
	presetMaxIterationsCeiling  = 32
	presetMaxTokensCeiling      = 64000
	presetMaxDurationSecCeiling = 600
	presetMaxToolCallsCeiling   = 32
)

// PresetDefaults returns the guardrail baseline (also the hard floor) for
// zero-config scene presets (Research / Content / Development). Real
// OpenAI-compatible gateways are slower and more tool-hungry than the local mock
// used by feature tests: the previous 60s/16000/12/12 defaults and the interim
// 180s/32000/12/16 baseline still hit "context deadline exceeded" and
// "max tool calls exceeded: limit 16" in real E2E runs (Development preset with
// four roles and clone/sandbox tools). Presets therefore start at
// 300s / 64000 tokens / 24 iterations / 32 tool calls; callers may only raise
// toward the server-side ceilings below, never lower the baseline.
func PresetDefaults() Policies {
	return Policies{
		MaxIterations:  24,
		MaxTokens:      presetMaxTokensCeiling,
		MaxDurationSec: 300,
		MaxToolCalls:   presetMaxToolCallsCeiling,
	}
}

// PresetPolicies applies a caller override on top of the preset baseline. The
// baseline is a floor: positive override values below it are ignored, values
// above it are clamped to the hard ceilings, so an untrusted client can neither
// remove nor weaken guardrails. AllowedTools always comes from the server-side
// preset role definition and is never taken from the request.
func PresetPolicies(allowedTools []string, override Policies) Policies {
	out := PresetDefaults()
	if override.MaxIterations > out.MaxIterations {
		out.MaxIterations = min(override.MaxIterations, presetMaxIterationsCeiling)
	}
	if override.MaxTokens > out.MaxTokens {
		out.MaxTokens = min(override.MaxTokens, presetMaxTokensCeiling)
	}
	if override.MaxDurationSec > out.MaxDurationSec {
		out.MaxDurationSec = min(override.MaxDurationSec, presetMaxDurationSecCeiling)
	}
	if override.MaxToolCalls > out.MaxToolCalls {
		out.MaxToolCalls = min(override.MaxToolCalls, presetMaxToolCallsCeiling)
	}
	out.AllowedTools = allowedTools
	return out
}

const (
	StatusActive   = "active"
	StatusArchived = "archived"
)

type Agent struct {
	ID               string    `json:"id"`
	OrganizationID   string    `json:"organization_id"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	Instructions     string    `json:"instructions"`
	ModelName        string    `json:"model_name"`
	ModelProviderID  string    `json:"model_provider_id,omitempty"`
	CapabilitiesJSON string    `json:"capabilities_json,omitempty"`
	PoliciesJSON     string    `json:"policies_json"`
	SeedKey          string    `json:"seed_key,omitempty"`
	Status           string    `json:"status"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type UsageRecord struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organization_id"`
	MissionRunID   string    `json:"mission_run_id"`
	ExecutionID    string    `json:"execution_id"`
	ModelProvider  string    `json:"model_provider"`
	ModelName      string    `json:"model_name"`
	InputTokens    int64     `json:"input_tokens"`
	OutputTokens   int64     `json:"output_tokens"`
	CostMicroUSD   int64     `json:"cost_micro_usd"`
	CreatedAt      time.Time `json:"created_at"`
}

type UsageSummary struct {
	TotalInputTokens  int64 `json:"total_input_tokens"`
	TotalOutputTokens int64 `json:"total_output_tokens"`
	TotalCostMicroUSD int64 `json:"total_cost_micro_usd"`
	CallCount         int64 `json:"call_count"`
}

type ModelProviderRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, cfg ModelProviderConfig) error
	Update(ctx context.Context, tc tenancy.TenantContext, cfg ModelProviderConfig) error
	Delete(ctx context.Context, tc tenancy.TenantContext, id string) error
	List(ctx context.Context, tc tenancy.TenantContext) ([]ModelProviderConfig, error)
	FindDefault(ctx context.Context, tc tenancy.TenantContext) (ModelProviderConfig, bool, error)
	FindByID(ctx context.Context, tc tenancy.TenantContext, id string) (ModelProviderConfig, error)
}

type AgentRepository interface {
	Create(ctx context.Context, tc tenancy.TenantContext, a Agent) error
	Update(ctx context.Context, tc tenancy.TenantContext, a Agent) error
	SetStatus(ctx context.Context, tc tenancy.TenantContext, agentID, status string, updatedAt time.Time) error
	FindByID(ctx context.Context, tc tenancy.TenantContext, agentID string) (Agent, error)
	List(ctx context.Context, tc tenancy.TenantContext) ([]Agent, error)
	FindBySeedKey(ctx context.Context, tc tenancy.TenantContext, seedKey string) (Agent, bool, error)
	StampSeedKeyByNames(ctx context.Context, tc tenancy.TenantContext, seedKey string, knownNames []string) (Agent, bool, error)
}

type UsageRepository interface {
	Append(ctx context.Context, rec UsageRecord) error
	Summarize(ctx context.Context, tc tenancy.TenantContext) (UsageSummary, error)
}
