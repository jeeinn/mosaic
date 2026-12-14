package agent

import "context"

// ModelCatalogEntry is one selectable model reported by a provider gateway.
type ModelCatalogEntry struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by,omitempty"`
}

// ModelCatalog is the Port for "list selectable models of a provider config".
// Implementation lives in providers/llm (ARCHITECTURE.md §3.4, ADR-012).
type ModelCatalog interface {
	ListModels(ctx context.Context, cfg *ModelProviderConfig, apiKey string) ([]ModelCatalogEntry, error)
}
