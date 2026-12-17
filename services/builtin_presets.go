package services

import (
	"context"
	"fmt"

	appagt "mosaic/application/agent"
	"mosaic/application/orchestrator"
	"mosaic/application/ports"
	domten "mosaic/domain/tenancy"
)

// builtinPresetProvisioner adapts the Agent and Orchestrator services to
// identity.BuiltinPresetProvisioner. Both steps are idempotent and run in one transaction.
type builtinPresetProvisioner struct {
	orch  *orchestrator.Service
	agent *appagt.Service
	tx    ports.TxManager
}

func (p builtinPresetProvisioner) EnsureBuiltinPresets(ctx context.Context, tc domten.TenantContext, projectID string) error {
	return p.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if _, err := p.agent.EnsureBuiltinMockProvider(txCtx, tc); err != nil {
			return fmt.Errorf("built-in mock provider: %w", err)
		}
		if _, err := p.orch.EnsureDevelopmentPreset(txCtx, tc, tc.WorkspaceID, projectID, false); err != nil {
			return fmt.Errorf("built-in development preset: %w", err)
		}
		return nil
	})
}

// ProvisionBuiltinPresets ensures the out-of-the-box defaults for one tenant's default workspace
// and default project: the built-in development preset (Architect / Programmer / Tester /
// Reviewer agents, team, workflow) and, when the organization has no provider yet, the built-in
// Mock LLM provider. Shared by login auto-provision and `db:seed builtin_presets`.
func (s *Services) ProvisionBuiltinPresets(ctx context.Context, tc domten.TenantContext, projectID string) error {
	p := builtinPresetProvisioner{orch: s.Orchestrator, agent: s.Agent, tx: s.Tx}
	return p.EnsureBuiltinPresets(ctx, tc, projectID)
}
