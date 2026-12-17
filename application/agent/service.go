package agent

import (
	"context"
	"fmt"
	"strings"

	appgov "mosaic/application/governance"
	"mosaic/application/localization"
	"mosaic/application/ports"
	domagt "mosaic/domain/agent"
	domgov "mosaic/domain/governance"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type CreateModelProviderInput struct {
	Name         string
	ProviderType domagt.ProviderType
	BaseURL      string
	DefaultModel string
	SecretID     string
	IsDefault    bool
}

type CreateAgentInput struct {
	Name            string
	Description     string
	Instructions    string
	ModelName       string
	ModelProviderID string
	Capabilities    []string
	Policies        domagt.Policies
}

type UpdateAgentInput struct {
	Name            string
	Description     string
	Instructions    string
	ModelName       string
	ModelProviderID string
	Capabilities    []string
	Policies        domagt.Policies
}

type Service struct {
	tx        ports.TxManager
	clock     ports.Clock
	cipher    domgov.SecretCipher
	providers domagt.ModelProviderRepository
	agents    domagt.AgentRepository
	secrets   domgov.SecretRepository
	usage     domagt.UsageRepository
	catalog   domagt.ModelCatalog
	gov       *appgov.Service
}

func NewService(
	tx ports.TxManager,
	clock ports.Clock,
	cipher domgov.SecretCipher,
	providers domagt.ModelProviderRepository,
	agents domagt.AgentRepository,
	secrets domgov.SecretRepository,
	usage domagt.UsageRepository,
	gov *appgov.Service,
) *Service {
	return &Service{
		tx:        tx,
		clock:     clock,
		cipher:    cipher,
		providers: providers,
		agents:    agents,
		secrets:   secrets,
		usage:     usage,
		gov:       gov,
	}
}

// ModelCatalogItem is the API-facing model directory entry.
type ModelCatalogItem struct {
	ID      string `json:"id"`
	OwnedBy string `json:"owned_by,omitempty"`
}

// ListProviderModels returns a live model catalog for one tenant-scoped provider.
func (s *Service) ListProviderModels(ctx context.Context, tc tenancy.TenantContext, providerID string) ([]ModelCatalogItem, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return nil, fmt.Errorf("%w: provider id is required", shared.ErrInvalidArgument)
	}
	cfg, err := s.providers.FindByID(ctx, tc, providerID)
	if err != nil {
		return nil, err
	}
	apiKey := ""
	if strings.TrimSpace(cfg.SecretID) != "" && s.cipher != nil && s.secrets != nil {
		sec, err := s.secrets.FindByID(ctx, tc, cfg.SecretID)
		if err != nil {
			return nil, err
		}
		apiKey, err = s.cipher.Decrypt(sec.CiphertextB64, sec.NonceB64, sec.KeyVersion)
		if err != nil {
			return nil, err
		}
	}
	items, err := s.catalog.ListModels(ctx, &cfg, apiKey)
	if err != nil {
		return []ModelCatalogItem{}, nil
	}
	out := make([]ModelCatalogItem, 0, len(items))
	for _, it := range items {
		out = append(out, ModelCatalogItem{ID: it.ID, OwnedBy: it.OwnedBy})
	}
	return out, nil
}

// ProbeModels lists models for a provider that has not been saved yet.
// The caller supplies the type, base URL, and an already stored credential.
func (s *Service) ProbeModels(ctx context.Context, tc tenancy.TenantContext, providerType domagt.ProviderType, baseURL, secretID string) ([]ModelCatalogItem, error) {
	if !tc.Role.CanManageSecrets() {
		return nil, shared.ErrForbidden
	}
	if !providerType.IsValid() {
		return nil, fmt.Errorf("%w: valid provider_type is required", shared.ErrInvalidArgument)
	}
	apiKey := ""
	secretID = strings.TrimSpace(secretID)
	if providerType != domagt.ProviderMock {
		if secretID == "" {
			return nil, shared.NewMessageError(shared.ErrInvalidArgument, "error.model_probe_need_secret")
		}
		if s.secrets == nil || s.cipher == nil {
			return nil, shared.NewMessageError(shared.ErrInvalidArgument, "error.model_probe_failed")
		}
		sec, err := s.secrets.FindByID(ctx, tc, secretID)
		if err != nil {
			return nil, err
		}
		apiKey, err = s.cipher.Decrypt(sec.CiphertextB64, sec.NonceB64, sec.KeyVersion)
		if err != nil {
			return nil, shared.NewMessageError(shared.ErrInvalidArgument, "error.model_probe_failed")
		}
	}
	items, err := s.catalog.ListModels(ctx, &domagt.ModelProviderConfig{
		ProviderType: providerType,
		BaseURL:      strings.TrimSpace(baseURL),
	}, apiKey)
	if err != nil {
		return nil, shared.NewMessageError(shared.ErrInvalidArgument, "error.model_probe_failed")
	}
	out := make([]ModelCatalogItem, 0, len(items))
	for _, it := range items {
		out = append(out, ModelCatalogItem{ID: it.ID, OwnedBy: it.OwnedBy})
	}
	return out, nil
}

func normalizeProviderInput(in CreateModelProviderInput) (name, model, secretID string, err error) {
	name = strings.TrimSpace(in.Name)
	model = strings.TrimSpace(in.DefaultModel)
	secretID = strings.TrimSpace(in.SecretID)
	if name == "" || model == "" || !in.ProviderType.IsValid() {
		return "", "", "", fmt.Errorf("%w: name, valid provider_type, and default_model are required", shared.ErrInvalidArgument)
	}
	if in.ProviderType != domagt.ProviderMock && secretID == "" {
		return "", "", "", fmt.Errorf("%w: secret_id is required for %s provider", shared.ErrInvalidArgument, in.ProviderType)
	}
	if in.ProviderType == domagt.ProviderMock {
		secretID = ""
	}
	return name, model, secretID, nil
}

func (s *Service) CreateModelProvider(ctx context.Context, tc tenancy.TenantContext, in CreateModelProviderInput) (domagt.ModelProviderSummaryDTO, error) {
	if !tc.Role.CanManageSecrets() {
		return domagt.ModelProviderSummaryDTO{}, shared.ErrForbidden
	}
	name, model, secretID, err := normalizeProviderInput(in)
	if err != nil {
		return domagt.ModelProviderSummaryDTO{}, err
	}
	if secretID != "" {
		if _, err := s.secrets.FindByID(ctx, tc, secretID); err != nil {
			return domagt.ModelProviderSummaryDTO{}, shared.ErrCrossTenantAccess
		}
	}

	now := s.clock.NowUTC()
	cfg := domagt.ModelProviderConfig{
		ID:             shared.NewID(shared.PrefixModelProvider),
		OrganizationID: tc.OrganizationID,
		Name:           name,
		ProviderType:   in.ProviderType,
		BaseURL:        strings.TrimSpace(in.BaseURL),
		DefaultModel:   model,
		SecretID:       secretID,
		IsDefault:      in.IsDefault,
		Status:         "active",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.providers.Create(txCtx, tc, cfg); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "model_provider.created", "model_provider", cfg.ID, "success", tc.RequestID, map[string]any{
			"name":          cfg.Name,
			"provider_type": string(cfg.ProviderType),
			"default_model": cfg.DefaultModel,
		})
	})
	if err != nil {
		return domagt.ModelProviderSummaryDTO{}, err
	}
	return cfg.ToSummaryDTO(), nil
}

// EnsureBuiltinMockProvider makes sure an organization that has not configured any LLM provider
// yet still gets an out-of-the-box default: one active mock provider ("内置测试模型" /
// "Built-in Test Model", is_default=1). Organizations that already have providers (mock or real)
// are left untouched, so the call is idempotent and never overrides a user's real LLM setup.
// Agents stay unbound and follow the organization's default provider, so once the user saves a
// real provider as default the built-in preset agents pick it up without rebinding.
func (s *Service) EnsureBuiltinMockProvider(ctx context.Context, tc tenancy.TenantContext) (string, error) {
	if !tc.Role.CanManageSecrets() {
		return "", shared.ErrForbidden
	}
	existing, err := s.providers.List(ctx, tc)
	if err != nil {
		return "", err
	}
	for _, p := range existing {
		if p.ProviderType == domagt.ProviderMock && p.Status == "active" {
			return p.ID, nil
		}
	}
	if len(existing) > 0 {
		return "", nil
	}

	name := localization.SeedTextFor(tc.UserLocale).MockProviderName
	now := s.clock.NowUTC()
	cfg := domagt.ModelProviderConfig{
		ID:             shared.NewID(shared.PrefixModelProvider),
		OrganizationID: tc.OrganizationID,
		Name:           name,
		ProviderType:   domagt.ProviderMock,
		DefaultModel:   "mock-mosaic-1",
		IsDefault:      true,
		Status:         "active",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.providers.Create(txCtx, tc, cfg); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "model_provider.builtin_seeded", "model_provider", cfg.ID, "success", tc.RequestID, map[string]any{
			"name":          cfg.Name,
			"provider_type": string(cfg.ProviderType),
			"default_model": cfg.DefaultModel,
		})
	})
	if err != nil {
		// A concurrent login or seed may have created the same built-in provider first.
		if again, listErr := s.providers.List(ctx, tc); listErr == nil {
			for _, p := range again {
				if p.ProviderType == domagt.ProviderMock && p.Status == "active" {
					return p.ID, nil
				}
			}
		}
		return "", err
	}
	return cfg.ID, nil
}

func (s *Service) UpdateModelProvider(ctx context.Context, tc tenancy.TenantContext, providerID string, in CreateModelProviderInput) (domagt.ModelProviderSummaryDTO, error) {
	if !tc.Role.CanManageSecrets() {
		return domagt.ModelProviderSummaryDTO{}, shared.ErrForbidden
	}
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return domagt.ModelProviderSummaryDTO{}, fmt.Errorf("%w: provider id is required", shared.ErrInvalidArgument)
	}
	name, model, secretID, err := normalizeProviderInput(in)
	if err != nil {
		return domagt.ModelProviderSummaryDTO{}, err
	}
	existing, err := s.providers.FindByID(ctx, tc, providerID)
	if err != nil {
		return domagt.ModelProviderSummaryDTO{}, err
	}
	if secretID != "" {
		if _, err := s.secrets.FindByID(ctx, tc, secretID); err != nil {
			return domagt.ModelProviderSummaryDTO{}, shared.ErrCrossTenantAccess
		}
	}
	existing.Name = name
	existing.ProviderType = in.ProviderType
	existing.BaseURL = strings.TrimSpace(in.BaseURL)
	existing.DefaultModel = model
	existing.SecretID = secretID
	existing.IsDefault = in.IsDefault
	existing.UpdatedAt = s.clock.NowUTC()
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.providers.Update(txCtx, tc, existing); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "model_provider.updated", "model_provider", existing.ID, "success", tc.RequestID, map[string]any{
			"name":          existing.Name,
			"provider_type": string(existing.ProviderType),
			"default_model": existing.DefaultModel,
		})
	})
	if err != nil {
		return domagt.ModelProviderSummaryDTO{}, err
	}
	return existing.ToSummaryDTO(), nil
}

func (s *Service) DeleteModelProvider(ctx context.Context, tc tenancy.TenantContext, providerID string) error {
	if !tc.Role.CanManageSecrets() {
		return shared.ErrForbidden
	}
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return fmt.Errorf("%w: provider id is required", shared.ErrInvalidArgument)
	}
	existing, err := s.providers.FindByID(ctx, tc, providerID)
	if err != nil {
		return err
	}
	agents, err := s.agents.List(ctx, tc)
	if err != nil {
		return err
	}
	for _, agt := range agents {
		if agt.ModelProviderID == existing.ID {
			return shared.NewMessageError(shared.ErrInvalidArgument, "error.model_provider_in_use")
		}
	}
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.providers.Delete(txCtx, tc, existing.ID); err != nil {
			return err
		}
		return s.gov.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "model_provider.deleted", "model_provider", existing.ID, "success", tc.RequestID, map[string]any{
			"name": existing.Name,
		})
	})
}

func (s *Service) ListModelProviders(ctx context.Context, tc tenancy.TenantContext) ([]domagt.ModelProviderSummaryDTO, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	list, err := s.providers.List(ctx, tc)
	if err != nil {
		return nil, err
	}
	out := make([]domagt.ModelProviderSummaryDTO, 0, len(list))
	for _, cfg := range list {
		out = append(out, cfg.ToSummaryDTO())
	}
	return out, nil
}

func encodeJSONField(v any) (string, error) {
	_, raw, err := shared.PayloadHash(v)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Service) CreateAgent(ctx context.Context, tc tenancy.TenantContext, in CreateAgentInput) (domagt.Agent, error) {
	if !tc.Role.CanWriteResources() {
		return domagt.Agent{}, shared.ErrForbidden
	}
	name := strings.TrimSpace(in.Name)
	instr := strings.TrimSpace(in.Instructions)
	model := strings.TrimSpace(in.ModelName)
	if model == "" {
		model = "default"
	}
	if name == "" || instr == "" {
		return domagt.Agent{}, fmt.Errorf("%w: agent name and instructions are required", shared.ErrInvalidArgument)
	}
	providerID, err := s.resolveBoundProviderID(ctx, tc, in.ModelProviderID)
	if err != nil {
		return domagt.Agent{}, err
	}
	now := s.clock.NowUTC()
	policies := in.Policies.WithDefaults()
	caps := in.Capabilities
	if caps == nil {
		caps = []string{}
	}
	if policies.AllowedTools == nil {
		policies.AllowedTools = []string{}
	}
	capsRaw, err := encodeJSONField(caps)
	if err != nil {
		return domagt.Agent{}, err
	}
	polRaw, err := encodeJSONField(policies)
	if err != nil {
		return domagt.Agent{}, err
	}
	agt := domagt.Agent{
		ID:               shared.NewID(shared.PrefixAgent),
		OrganizationID:   tc.OrganizationID,
		Name:             name,
		Description:      strings.TrimSpace(in.Description),
		Instructions:     instr,
		ModelName:        model,
		ModelProviderID:  providerID,
		CapabilitiesJSON: capsRaw,
		PoliciesJSON:     polRaw,
		Status:           domagt.StatusActive,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.agents.Create(txCtx, tc, agt)
	})
	if err != nil {
		return domagt.Agent{}, err
	}
	return agt, nil
}

// UpdateAgent updates the live Agent row in place; subsequent pipeline nodes read it immediately.
func (s *Service) UpdateAgent(ctx context.Context, tc tenancy.TenantContext, agentID string, in UpdateAgentInput) (domagt.Agent, error) {
	if !tc.Role.CanWriteResources() {
		return domagt.Agent{}, shared.ErrForbidden
	}
	existing, err := s.agents.FindByID(ctx, tc, agentID)
	if err != nil {
		return domagt.Agent{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = existing.Name
	}
	desc := strings.TrimSpace(in.Description)
	if desc == "" {
		desc = existing.Description
	}
	instr := strings.TrimSpace(in.Instructions)
	if instr == "" {
		return domagt.Agent{}, fmt.Errorf("%w: instructions are required", shared.ErrInvalidArgument)
	}
	model := strings.TrimSpace(in.ModelName)
	if model == "" {
		model = "default"
	}
	providerID, err := s.resolveBoundProviderID(ctx, tc, in.ModelProviderID)
	if err != nil {
		return domagt.Agent{}, err
	}
	policies := in.Policies.WithDefaults()
	caps := in.Capabilities
	if caps == nil {
		caps = []string{}
	}
	if policies.AllowedTools == nil {
		policies.AllowedTools = []string{}
	}
	capsRaw, err := encodeJSONField(caps)
	if err != nil {
		return domagt.Agent{}, err
	}
	polRaw, err := encodeJSONField(policies)
	if err != nil {
		return domagt.Agent{}, err
	}
	now := s.clock.NowUTC()
	existing.Name = name
	existing.Description = desc
	existing.Instructions = instr
	existing.ModelName = model
	existing.ModelProviderID = providerID
	existing.CapabilitiesJSON = capsRaw
	existing.PoliciesJSON = polRaw
	existing.UpdatedAt = now
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.agents.Update(txCtx, tc, existing)
	})
	if err != nil {
		return domagt.Agent{}, err
	}
	return existing, nil
}

func (s *Service) ListAgents(ctx context.Context, tc tenancy.TenantContext) ([]domagt.Agent, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.agents.List(ctx, tc)
}

func (s *Service) ArchiveAgent(ctx context.Context, tc tenancy.TenantContext, agentID string) (domagt.Agent, error) {
	if !tc.Role.CanWriteResources() {
		return domagt.Agent{}, shared.ErrForbidden
	}
	if err := s.agents.SetStatus(ctx, tc, agentID, domagt.StatusArchived, s.clock.NowUTC()); err != nil {
		return domagt.Agent{}, err
	}
	return s.agents.FindByID(ctx, tc, agentID)
}

func (s *Service) resolveBoundProviderID(ctx context.Context, tc tenancy.TenantContext, raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return "", nil
	}
	if _, err := s.providers.FindByID(ctx, tc, id); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Service) UsageSummary(ctx context.Context, tc tenancy.TenantContext) (domagt.UsageSummary, error) {
	if !tc.Role.CanRead() {
		return domagt.UsageSummary{}, shared.ErrForbidden
	}
	return s.usage.Summarize(ctx, tc)
}

// WithModelCatalog injects the model catalog Port (ARCHITECTURE.md §3.4).
func (s *Service) WithModelCatalog(catalog domagt.ModelCatalog) { s.catalog = catalog }
