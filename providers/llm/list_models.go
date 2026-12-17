package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"mosaic/domain/agent"
)

// ModelListItem is one entry from a provider model catalog (not persisted).
type ModelListItem struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by,omitempty"`
}

// ListModels fetches optional model IDs for the given provider config.
// Mock returns a fixed short list. OpenAI-compatible gateways use GET {base}/models.
// Anthropic and unknown types return an empty list (UI falls back to hand-fill).
// On upstream failure the error is returned so the API can still respond with items:[].
func ListModels(ctx context.Context, cfg *agent.ModelProviderConfig, apiKey string) ([]ModelListItem, error) {
	if cfg == nil || cfg.ProviderType == agent.ProviderMock {
		return []ModelListItem{
			{ID: "mock-mosaic-1", OwnedBy: "mosaic"},
			{ID: "mock-mosaic-fast", OwnedBy: "mosaic"},
		}, nil
	}
	switch cfg.ProviderType {
	case agent.ProviderOpenAI:
		return listOpenAICompatibleModels(ctx, cfg.BaseURL, apiKey)
	case agent.ProviderAnthropic:
		return nil, nil
	default:
		return nil, nil
	}
}

func listOpenAICompatibleModels(ctx context.Context, baseURL, apiKey string) ([]ModelListItem, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	client := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(apiKey) != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list models request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		// Do not echo upstream body (may contain sensitive details).
		return nil, fmt.Errorf("list models upstream status %d", resp.StatusCode)
	}
	var parsed struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("decode models response: %w", err)
	}
	out := make([]ModelListItem, 0, len(parsed.Data))
	for _, row := range parsed.Data {
		id := strings.TrimSpace(row.ID)
		if id == "" {
			continue
		}
		out = append(out, ModelListItem{ID: id, OwnedBy: strings.TrimSpace(row.OwnedBy)})
	}
	return out, nil
}
