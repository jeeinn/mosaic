package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"mosaic/adapters/orm"
	queueadapter "mosaic/adapters/queue"
	"mosaic/application/ports"
	"mosaic/application/system"
)

// Services wires application services to concrete framework adapters.
type Services struct {
	Tx         ports.TxManager
	Clock      ports.Clock
	Jobs       ports.JobDispatcher
	Workflows  ports.WorkflowEnginePort
	System     *system.Service
}

func New(env *config.Env, app *laravel.App) Services {
	clock := orm.SystemClock{}
	return Services{
		Tx:        orm.TxManager{},
		Clock:     clock,
		Jobs:      queueadapter.JobDispatcher{},
		Workflows: queueadapter.WorkflowEngine{},
		System:    system.NewService(clock),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
