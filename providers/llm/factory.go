package llm

import (
	"fmt"

	"mosaic/domain/agent"
	domrt "mosaic/domain/runtime"
)

// Factory builds a concrete ModelProvider from persisted provider config + decrypted API key.
type Factory struct {
	MockFallback *MockProvider
}

func (f Factory) Build(cfg *agent.ModelProviderConfig, apiKey string) (domrt.ModelProvider, error) {
	if cfg == nil || cfg.ProviderType == agent.ProviderMock {
		if f.MockFallback != nil {
			return f.MockFallback, nil
		}
		return &MockProvider{}, nil
	}
	switch cfg.ProviderType {
	case agent.ProviderOpenAI:
		return &OpenAIProvider{BaseURL: cfg.BaseURL, APIKey: apiKey}, nil
	case agent.ProviderAnthropic:
		return &AnthropicProvider{BaseURL: cfg.BaseURL, APIKey: apiKey}, nil
	default:
		return nil, fmt.Errorf("unsupported model provider type: %s", cfg.ProviderType)
	}
}
