package tools

import (
	"context"
	"fmt"
	"time"

	"mosaic/domain/mission"
	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

// IdempotentToolWrapper protects side-effectful tools against duplicate external execution
// across Worker retries or crash recovery using deterministic idempotency keys (AC-09).
type IdempotentToolWrapper struct {
	Inner        domrt.Tool
	MissionRunID string
	ExecutionID  string
	ScopeKey     string // e.g., work_item_id so retries share the exact same key!
	Repo         mission.SideEffectRepository
}

func (w IdempotentToolWrapper) Spec() domrt.ToolSpec {
	return w.Inner.Spec()
}

func (w IdempotentToolWrapper) Execute(ctx context.Context, tc tenancy.TenantContext, args map[string]any) (string, error) {
	spec := w.Inner.Spec()
	if !spec.HasSideEffect || w.Repo == nil {
		return w.Inner.Execute(ctx, tc, args)
	}

	argsHash, _, err := shared.PayloadHash(args)
	if err != nil {
		return "", err
	}
	scope := w.ScopeKey
	if scope == "" {
		scope = w.ExecutionID
	}
	idemKey := fmt.Sprintf("se:%s:%s:%s:%s", w.MissionRunID, scope, spec.Name, argsHash[:16])

	if existing, ok, err := w.Repo.Find(ctx, tc.OrganizationID, idemKey); err == nil && ok && existing.Status == "confirmed" {
		return existing.OutputText, nil
	}

	out, execErr := w.Inner.Execute(ctx, tc, args)
	if execErr != nil {
		return "", execErr
	}

	_ = w.Repo.Record(ctx, mission.SideEffectRecord{
		OrganizationID: tc.OrganizationID,
		IdempotencyKey: idemKey,
		MissionRunID:   w.MissionRunID,
		ExecutionID:    w.ExecutionID,
		ToolName:       spec.Name,
		Status:         "confirmed",
		OutputText:     out,
		CreatedAt:      time.Now().UTC(),
	})
	return out, nil
}
