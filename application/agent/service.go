package agent

import (
	"context"
	"fmt"
	"strings"

	appgov "mosaic/application/governance"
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
// Upstream failures yield an empty list (no error) so the UI can fall back to hand-fill.
// Cross-tenant / missing provider IDs still return an error.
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

func (s *Service) CreateModelProvider(ctx context.Context, tc tenancy.TenantContext, in CreateModelProviderInput) (domagt.ModelProviderSummaryDTO, error) {
	if !tc.Role.CanManageSecrets() {
		return domagt.ModelProviderSummaryDTO{}, shared.ErrForbidden
	}
	name := strings.TrimSpace(in.Name)
	model := strings.TrimSpace(in.DefaultModel)
	if name == "" || model == "" || !in.ProviderType.IsValid() {
		return domagt.ModelProviderSummaryDTO{}, fmt.Errorf("%w: name, valid provider_type, and default_model are required", shared.ErrInvalidArgument)
	}
	if in.ProviderType != domagt.ProviderMock {
		if strings.TrimSpace(in.SecretID) == "" {
			return domagt.ModelProviderSummaryDTO{}, fmt.Errorf("%w: secret_id is required for %s provider", shared.ErrInvalidArgument, in.ProviderType)
		}
		if _, err := s.secrets.FindByID(ctx, tc, in.SecretID); err != nil {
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
		SecretID:       strings.TrimSpace(in.SecretID),
		IsDefault:      in.IsDefault,
		Status:         "active",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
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

func (s *Service) CreateAgent(ctx context.Context, tc tenancy.TenantContext, in CreateAgentInput) (domagt.Agent, domagt.AgentVersion, error) {
	if !tc.Role.CanWriteResources() {
		return domagt.Agent{}, domagt.AgentVersion{}, shared.ErrForbidden
	}
	name := strings.TrimSpace(in.Name)
	instr := strings.TrimSpace(in.Instructions)
	model := strings.TrimSpace(in.ModelName)
	if model == "" {
		model = "default"
	}
	if name == "" || instr == "" {
		return domagt.Agent{}, domagt.AgentVersion{}, fmt.Errorf("%w: agent name and instructions are required", shared.ErrInvalidArgument)
	}
	providerID, err := s.resolveBoundProviderID(ctx, tc, in.ModelProviderID)
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}

	now := s.clock.NowUTC()
	agentID := shared.NewID(shared.PrefixAgent)
	verID := shared.NewID(shared.PrefixAgentVersion)

	policies := in.Policies.WithDefaults()
	caps := in.Capabilities
	if caps == nil {
		caps = []string{}
	}
	if policies.AllowedTools == nil {
		policies.AllowedTools = []string{}
	}

	_, capsRaw, err := shared.PayloadHash(caps)
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	_, polRaw, err := shared.PayloadHash(policies)
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	verHash, _, err := shared.PayloadHash(map[string]any{
		"agent_id":          agentID,
		"version_number":    1,
		"instructions":      instr,
		"model_name":        model,
		"model_provider_id": providerID,
		"capabilities":      caps,
		"policies":          policies,
	})
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}

	agt := domagt.Agent{
		ID:               agentID,
		OrganizationID:   tc.OrganizationID,
		Name:             name,
		Description:      strings.TrimSpace(in.Description),
		CurrentVersionID: verID,
		Status:           domagt.StatusActive,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	ver := domagt.AgentVersion{
		ID:               verID,
		OrganizationID:   tc.OrganizationID,
		AgentID:          agentID,
		VersionNumber:    1,
		Instructions:     instr,
		ModelName:        model,
		ModelProviderID:  providerID,
		CapabilitiesJSON: string(capsRaw),
		PoliciesJSON:     string(polRaw),
		PayloadHash:      verHash,
		CreatedAt:        now,
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.agents.CreateWithVersion(txCtx, tc, agt, ver)
	})
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	return agt, ver, nil
}

// UpdateAgent creates a new immutable Append-Only AgentVersion without mutating historical versions (AC-07).
func (s *Service) UpdateAgent(ctx context.Context, tc tenancy.TenantContext, agentID string, in UpdateAgentInput) (domagt.Agent, domagt.AgentVersion, error) {
	if !tc.Role.CanWriteResources() {
		return domagt.Agent{}, domagt.AgentVersion{}, shared.ErrForbidden
	}
	existing, err := s.agents.FindByID(ctx, tc, agentID)
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	versions, err := s.agents.ListVersions(ctx, tc, agentID)
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	nextVerNum := len(versions) + 1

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
		return domagt.Agent{}, domagt.AgentVersion{}, fmt.Errorf("%w: instructions required for new agent version", shared.ErrInvalidArgument)
	}
	model := strings.TrimSpace(in.ModelName)
	if model == "" {
		model = "default"
	}
	providerID, err := s.resolveBoundProviderID(ctx, tc, in.ModelProviderID)
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	policies := in.Policies.WithDefaults()
	caps := in.Capabilities
	if caps == nil {
		caps = []string{}
	}
	if policies.AllowedTools == nil {
		policies.AllowedTools = []string{}
	}

	_, capsRaw, err := shared.PayloadHash(caps)
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	_, polRaw, err := shared.PayloadHash(policies)
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	verHash, _, err := shared.PayloadHash(map[string]any{
		"agent_id":          agentID,
		"version_number":    nextVerNum,
		"instructions":      instr,
		"model_name":        model,
		"model_provider_id": providerID,
		"capabilities":      caps,
		"policies":          policies,
	})
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}

	now := s.clock.NowUTC()
	ver := domagt.AgentVersion{
		ID:               shared.NewID(shared.PrefixAgentVersion),
		OrganizationID:   tc.OrganizationID,
		AgentID:          agentID,
		VersionNumber:    nextVerNum,
		Instructions:     instr,
		ModelName:        model,
		ModelProviderID:  providerID,
		CapabilitiesJSON: string(capsRaw),
		PoliciesJSON:     string(polRaw),
		PayloadHash:      verHash,
		CreatedAt:        now,
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		return s.agents.AppendVersion(txCtx, tc, agentID, name, desc, ver, now)
	})
	if err != nil {
		return domagt.Agent{}, domagt.AgentVersion{}, err
	}
	existing.Name = name
	existing.Description = desc
	existing.CurrentVersionID = ver.ID
	existing.UpdatedAt = now
	return existing, ver, nil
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

func (s *Service) ListAgentVersions(ctx context.Context, tc tenancy.TenantContext, agentID string) ([]domagt.AgentVersion, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	return s.agents.ListVersions(ctx, tc, agentID)
}

func (s *Service) UsageSummary(ctx context.Context, tc tenancy.TenantContext) (domagt.UsageSummary, error) {
	if !tc.Role.CanRead() {
		return domagt.UsageSummary{}, shared.ErrForbidden
	}
	return s.usage.Summarize(ctx, tc)
}

// WithModelCatalog injects the model catalog Port (ARCHITECTURE.md §3.4).
func (s *Service) WithModelCatalog(catalog domagt.ModelCatalog) { s.catalog = catalog }
