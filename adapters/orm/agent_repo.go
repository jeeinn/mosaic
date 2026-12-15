package orm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/db"

	"mosaic/domain/agent"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

// --- ModelProviderRepository ---

type ModelProviderRepository struct{}

var _ agent.ModelProviderRepository = ModelProviderRepository{}

type providerRow struct {
	ID             string    `db:"id"`
	OrganizationID string    `db:"organization_id"`
	Name           string    `db:"name"`
	ProviderType   string    `db:"provider_type"`
	BaseURL        string    `db:"base_url"`
	DefaultModel   string    `db:"default_model"`
	SecretID       *string   `db:"secret_id"`
	IsDefault      int64     `db:"is_default"`
	Status         string    `db:"status"`
	CreatedAt      time.Time `db:"created_at"`
	UpdatedAt      time.Time `db:"updated_at"`
}

func (r providerRow) toDomain() agent.ModelProviderConfig {
	secID := ""
	if r.SecretID != nil {
		secID = *r.SecretID
	}
	return agent.ModelProviderConfig{
		ID:             r.ID,
		OrganizationID: r.OrganizationID,
		Name:           r.Name,
		ProviderType:   agent.ProviderType(r.ProviderType),
		BaseURL:        r.BaseURL,
		DefaultModel:   r.DefaultModel,
		SecretID:       secID,
		IsDefault:      r.IsDefault == 1,
		Status:         r.Status,
		CreatedAt:      r.CreatedAt.UTC(),
		UpdatedAt:      r.UpdatedAt.UTC(),
	}
}

func (ModelProviderRepository) Create(ctx context.Context, tc tenancy.TenantContext, cfg agent.ModelProviderConfig) error {
	if cfg.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	if cfg.IsDefault {
		if _, err := db.Exec(ctx, `UPDATE model_providers SET is_default = 0 WHERE organization_id = ?`, tc.OrganizationID); err != nil {
			return err
		}
	}
	var secID any
	if cfg.SecretID != "" {
		secID = cfg.SecretID
	}
	isDef := int64(0)
	if cfg.IsDefault {
		isDef = 1
	}
	_, err := db.Exec(ctx,
		`INSERT INTO model_providers (id, organization_id, name, provider_type, base_url, default_model, secret_id, is_default, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		cfg.ID, tc.OrganizationID, cfg.Name, string(cfg.ProviderType), cfg.BaseURL, cfg.DefaultModel, secID, isDef, cfg.Status, formatUTC(cfg.CreatedAt), formatUTC(cfg.UpdatedAt))
	if err != nil {
		if db.FailureOf(err) == db.UniqueViolation {
			return fmt.Errorf("%w: model provider name already exists", shared.ErrInvalidArgument)
		}
		if db.FailureOf(err) == db.ForeignKeyViolation {
			return shared.ErrCrossTenantAccess
		}
		return err
	}
	return nil
}

func (ModelProviderRepository) List(ctx context.Context, tc tenancy.TenantContext) ([]agent.ModelProviderConfig, error) {
	rows, err := db.Select[providerRow](ctx,
		`SELECT id, organization_id, name, provider_type, base_url, default_model, secret_id, is_default, status, created_at, updated_at
		 FROM model_providers WHERE organization_id = ? ORDER BY is_default DESC, id DESC`, tc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]agent.ModelProviderConfig, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (ModelProviderRepository) FindDefault(ctx context.Context, tc tenancy.TenantContext) (agent.ModelProviderConfig, bool, error) {
	row, err := db.SelectOne[providerRow](ctx,
		`SELECT id, organization_id, name, provider_type, base_url, default_model, secret_id, is_default, status, created_at, updated_at
		 FROM model_providers WHERE organization_id = ? AND status = 'active' ORDER BY is_default DESC, id DESC LIMIT 1`, tc.OrganizationID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return agent.ModelProviderConfig{}, false, nil
		}
		return agent.ModelProviderConfig{}, false, err
	}
	return row.toDomain(), true, nil
}

func (ModelProviderRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, id string) (agent.ModelProviderConfig, error) {
	row, err := db.SelectOne[providerRow](ctx,
		`SELECT id, organization_id, name, provider_type, base_url, default_model, secret_id, is_default, status, created_at, updated_at
		 FROM model_providers WHERE organization_id = ? AND id = ?`, tc.OrganizationID, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return agent.ModelProviderConfig{}, shared.ErrNotFound
		}
		return agent.ModelProviderConfig{}, err
	}
	return row.toDomain(), nil
}

// --- AgentRepository ---

type AgentRepository struct{}

var _ agent.AgentRepository = AgentRepository{}

type agentRow struct {
	ID               string    `db:"id"`
	OrganizationID   string    `db:"organization_id"`
	Name             string    `db:"name"`
	Description      string    `db:"description"`
	CurrentVersionID *string   `db:"current_version_id"`
	SeedKey          *string   `db:"seed_key"`
	Status           string    `db:"status"`
	CreatedAt        time.Time `db:"created_at"`
	UpdatedAt        time.Time `db:"updated_at"`
}

func (r agentRow) toDomain() agent.Agent {
	curVer := ""
	if r.CurrentVersionID != nil {
		curVer = *r.CurrentVersionID
	}
	seedKey := ""
	if r.SeedKey != nil {
		seedKey = *r.SeedKey
	}
	status := r.Status
	if status == "" {
		status = agent.StatusActive
	}
	return agent.Agent{
		ID:               r.ID,
		OrganizationID:   r.OrganizationID,
		Name:             r.Name,
		Description:      r.Description,
		CurrentVersionID: curVer,
		SeedKey:          seedKey,
		Status:           status,
		CreatedAt:        r.CreatedAt.UTC(),
		UpdatedAt:        r.UpdatedAt.UTC(),
	}
}

type agentVerRow struct {
	ID               string    `db:"id"`
	OrganizationID   string    `db:"organization_id"`
	AgentID          string    `db:"agent_id"`
	VersionNumber    int64     `db:"version_number"`
	Instructions     string    `db:"instructions"`
	ModelName        string    `db:"model_name"`
	ModelProviderID  string    `db:"model_provider_id"`
	CapabilitiesJSON string    `db:"capabilities_json"`
	PoliciesJSON     string    `db:"policies_json"`
	PayloadHash      string    `db:"payload_hash"`
	CreatedAt        time.Time `db:"created_at"`
}

func (r agentVerRow) toDomain() agent.AgentVersion {
	return agent.AgentVersion{
		ID:               r.ID,
		OrganizationID:   r.OrganizationID,
		AgentID:          r.AgentID,
		VersionNumber:    int(r.VersionNumber),
		Instructions:     r.Instructions,
		ModelName:        r.ModelName,
		ModelProviderID:  r.ModelProviderID,
		CapabilitiesJSON: r.CapabilitiesJSON,
		PoliciesJSON:     r.PoliciesJSON,
		PayloadHash:      r.PayloadHash,
		CreatedAt:        r.CreatedAt.UTC(),
	}
}

func (AgentRepository) CreateWithVersion(ctx context.Context, tc tenancy.TenantContext, a agent.Agent, v agent.AgentVersion) error {
	if a.OrganizationID != tc.OrganizationID || v.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	status := a.Status
	if status == "" {
		status = agent.StatusActive
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO agents (id, organization_id, name, description, current_version_id, status, seed_key, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, tc.OrganizationID, a.Name, a.Description, a.CurrentVersionID, status, nullableSeedKey(a.SeedKey), formatUTC(a.CreatedAt), formatUTC(a.UpdatedAt)); err != nil {
		if db.FailureOf(err) == db.UniqueViolation {
			return fmt.Errorf("%w: agent seed key already exists", shared.ErrInvalidArgument)
		}
		return err
	}
	_, err := db.Exec(ctx,
		`INSERT INTO agent_versions (id, organization_id, agent_id, version_number, instructions, model_name, model_provider_id, capabilities_json, policies_json, payload_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, tc.OrganizationID, v.AgentID, v.VersionNumber, v.Instructions, v.ModelName, v.ModelProviderID, v.CapabilitiesJSON, v.PoliciesJSON, v.PayloadHash, formatUTC(v.CreatedAt))
	return err
}

func (AgentRepository) AppendVersion(ctx context.Context, tc tenancy.TenantContext, agentID, name, description string, v agent.AgentVersion, updatedAt time.Time) error {
	if v.OrganizationID != tc.OrganizationID {
		return shared.ErrCrossTenantAccess
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO agent_versions (id, organization_id, agent_id, version_number, instructions, model_name, model_provider_id, capabilities_json, policies_json, payload_hash, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.ID, tc.OrganizationID, agentID, v.VersionNumber, v.Instructions, v.ModelName, v.ModelProviderID, v.CapabilitiesJSON, v.PoliciesJSON, v.PayloadHash, formatUTC(v.CreatedAt)); err != nil {
		return err
	}
	res, err := db.Exec(ctx,
		`UPDATE agents SET name = ?, description = ?, current_version_id = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		name, description, v.ID, formatUTC(updatedAt), tc.OrganizationID, agentID)
	if err != nil {
		return err
	}
	aff, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (AgentRepository) SetStatus(ctx context.Context, tc tenancy.TenantContext, agentID, status string, updatedAt time.Time) error {
	res, err := db.Exec(ctx,
		`UPDATE agents SET status = ?, updated_at = ? WHERE organization_id = ? AND id = ?`,
		status, formatUTC(updatedAt), tc.OrganizationID, agentID)
	if err != nil {
		return err
	}
	aff, _ := res.RowsAffected()
	if aff == 0 {
		return shared.ErrNotFound
	}
	return nil
}

func (AgentRepository) FindByID(ctx context.Context, tc tenancy.TenantContext, agentID string) (agent.Agent, error) {
	row, err := db.SelectOne[agentRow](ctx,
		`SELECT id, organization_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM agents WHERE organization_id = ? AND id = ?`, tc.OrganizationID, agentID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return agent.Agent{}, shared.ErrNotFound
		}
		return agent.Agent{}, err
	}
	return row.toDomain(), nil
}

func (AgentRepository) List(ctx context.Context, tc tenancy.TenantContext) ([]agent.Agent, error) {
	rows, err := db.Select[agentRow](ctx,
		`SELECT id, organization_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM agents WHERE organization_id = ? AND status = 'active' ORDER BY id ASC`, tc.OrganizationID)
	if err != nil {
		return nil, err
	}
	out := make([]agent.Agent, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

func (AgentRepository) FindBySeedKey(ctx context.Context, tc tenancy.TenantContext, seedKey string) (agent.Agent, bool, error) {
	if strings.TrimSpace(seedKey) == "" {
		return agent.Agent{}, false, nil
	}
	row, err := db.SelectOne[agentRow](ctx,
		`SELECT id, organization_id, name, description, current_version_id, seed_key, status, created_at, updated_at
		 FROM agents WHERE organization_id = ? AND seed_key = ? LIMIT 1`, tc.OrganizationID, seedKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return agent.Agent{}, false, nil
		}
		return agent.Agent{}, false, err
	}
	return row.toDomain(), true, nil
}

func (r AgentRepository) StampSeedKeyByNames(ctx context.Context, tc tenancy.TenantContext, seedKey string, knownNames []string) (agent.Agent, bool, error) {
	if strings.TrimSpace(seedKey) == "" || len(knownNames) == 0 {
		return agent.Agent{}, false, nil
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(knownNames)), ",")
	args := make([]any, 0, len(knownNames)+1)
	args = append(args, tc.OrganizationID)
	for _, name := range knownNames {
		args = append(args, name)
	}
	query := `SELECT id FROM agents WHERE organization_id = ? AND seed_key IS NULL AND name IN (` + placeholders + `)
		ORDER BY CASE WHEN status = 'active' THEN 0 ELSE 1 END, id ASC LIMIT 1`
	id, err := db.SelectOne[string](ctx, query, args...)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return agent.Agent{}, false, nil
		}
		return agent.Agent{}, false, err
	}
	if _, err := db.Exec(ctx,
		`UPDATE agents SET seed_key = ? WHERE organization_id = ? AND id = ? AND seed_key IS NULL`,
		seedKey, tc.OrganizationID, id); err != nil {
		return agent.Agent{}, false, err
	}
	return r.FindBySeedKey(ctx, tc, seedKey)
}

func (AgentRepository) FindVersionByID(ctx context.Context, tc tenancy.TenantContext, versionID string) (agent.AgentVersion, error) {
	row, err := db.SelectOne[agentVerRow](ctx,
		`SELECT id, organization_id, agent_id, version_number, instructions, model_name, model_provider_id, capabilities_json, policies_json, payload_hash, created_at
		 FROM agent_versions WHERE organization_id = ? AND id = ?`, tc.OrganizationID, versionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || isNotFound(err) {
			return agent.AgentVersion{}, shared.ErrNotFound
		}
		return agent.AgentVersion{}, err
	}
	return row.toDomain(), nil
}

func (AgentRepository) ListVersions(ctx context.Context, tc tenancy.TenantContext, agentID string) ([]agent.AgentVersion, error) {
	rows, err := db.Select[agentVerRow](ctx,
		`SELECT id, organization_id, agent_id, version_number, instructions, model_name, model_provider_id, capabilities_json, policies_json, payload_hash, created_at
		 FROM agent_versions WHERE organization_id = ? AND agent_id = ? ORDER BY version_number ASC`, tc.OrganizationID, agentID)
	if err != nil {
		return nil, err
	}
	out := make([]agent.AgentVersion, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.toDomain())
	}
	return out, nil
}

// --- UsageRepository ---

type UsageRepository struct{}

var _ agent.UsageRepository = UsageRepository{}

func (UsageRepository) Append(ctx context.Context, rec agent.UsageRecord) error {
	_, err := db.Exec(ctx,
		`INSERT INTO usage_records (id, organization_id, mission_run_id, execution_id, model_provider, model_name, input_tokens, output_tokens, cost_micro_usd, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.OrganizationID, rec.MissionRunID, rec.ExecutionID, rec.ModelProvider, rec.ModelName, rec.InputTokens, rec.OutputTokens, rec.CostMicroUSD, formatUTC(rec.CreatedAt))
	return err
}

type usageSumRow struct {
	InputTokens  int64 `db:"input_tokens"`
	OutputTokens int64 `db:"output_tokens"`
	CostMicroUSD int64 `db:"cost_micro_usd"`
	CallCount    int64 `db:"call_count"`
}

func (UsageRepository) Summarize(ctx context.Context, tc tenancy.TenantContext) (agent.UsageSummary, error) {
	row, err := db.SelectOne[usageSumRow](ctx,
		`SELECT COALESCE(SUM(input_tokens), 0) AS input_tokens,
		        COALESCE(SUM(output_tokens), 0) AS output_tokens,
		        COALESCE(SUM(cost_micro_usd), 0) AS cost_micro_usd,
		        COUNT(*) AS call_count
		 FROM usage_records WHERE organization_id = ?`, tc.OrganizationID)
	if err != nil {
		return agent.UsageSummary{}, err
	}
	return agent.UsageSummary{
		TotalInputTokens:  row.InputTokens,
		TotalOutputTokens: row.OutputTokens,
		TotalCostMicroUSD: row.CostMicroUSD,
		CallCount:         row.CallCount,
	}, nil
}
