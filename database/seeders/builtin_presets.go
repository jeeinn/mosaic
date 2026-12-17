package seeders

import (
	"context"
	"fmt"

	"go.laravel.com/db"

	"mosaic/domain/tenancy"
	"mosaic/services"
)

// builtinPresets backfills the out-of-the-box defaults into every bootstrapped account's
// default workspace and default project:
//   - the built-in development preset: Architect / Programmer / Tester / Reviewer agents,
//     the development team, its workflow, and the team's link to the default project
//     (idempotent by seed_key; live edits are never overwritten);
//   - the built-in Mock LLM provider, only for organizations that have no model provider yet.
//
// New registrations receive the same rows automatically from EnsureAutoProvision. This seeder is
// the CLI path for existing databases after a deploy: `db:seed`, `db:seed builtin_presets`, or
// `migrate --seed`.
func builtinPresets(ctx context.Context) error {
	svc := services.From(ctx)
	if svc == nil {
		return fmt.Errorf("builtin_presets: application services are not available in context")
	}
	type bootstrapRow struct {
		UserID         string `db:"user_id"`
		OrganizationID string `db:"default_organization_id"`
		WorkspaceID    string `db:"default_workspace_id"`
		ProjectID      string `db:"default_project_id"`
		Locale         string `db:"locale"`
	}
	rows, err := db.Select[bootstrapRow](ctx, `
		SELECT b.user_id, b.default_organization_id, b.default_workspace_id, b.default_project_id, u.locale
		  FROM user_bootstrap_states b
		  INNER JOIN users u ON u.id = b.user_id
		 ORDER BY b.user_id ASC`)
	if err != nil {
		return fmt.Errorf("builtin_presets: list bootstrapped users: %w", err)
	}
	for _, row := range rows {
		tc := tenancy.TenantContext{
			OrganizationID: row.OrganizationID,
			WorkspaceID:    row.WorkspaceID,
			UserID:         row.UserID,
			UserLocale:     row.Locale,
			Role:           tenancy.RoleOwner,
			RequestID:      "db:seed:builtin_presets",
		}
		if err := svc.ProvisionBuiltinPresets(ctx, tc, row.ProjectID); err != nil {
			return fmt.Errorf("builtin_presets: organization %s: %w", row.OrganizationID, err)
		}
	}
	return nil
}
