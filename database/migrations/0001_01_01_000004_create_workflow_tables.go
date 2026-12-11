package migrations

import (
	"context"

	"go.laravel.com/workflow"
)

func createWorkflowTables(ctx context.Context) error {
	return workflow.CreateTables(ctx)
}
