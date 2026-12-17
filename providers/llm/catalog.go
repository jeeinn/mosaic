package llm

import (
	"context"

	domagt "mosaic/domain/agent"
)

// Catalog adapts ListModels to domain/agent.ModelCatalog (ARCHITECTURE.md §3.4, ADR-012).
type Catalog struct{}

// NewCatalog returns the Port implementation wired in services/services.go.
func NewCatalog() Catalog { return Catalog{} }

func (Catalog) ListModels(ctx context.Context, cfg *domagt.ModelProviderConfig, apiKey string) ([]domagt.ModelCatalogEntry, error) {
	items, err := ListModels(ctx, cfg, apiKey)
	if err != nil {
		return nil, err
	}
	out := make([]domagt.ModelCatalogEntry, 0, len(items))
	for _, it := range items {
		out = append(out, domagt.ModelCatalogEntry{ID: it.ID, OwnedBy: it.OwnedBy})
	}
	return out, nil
}
