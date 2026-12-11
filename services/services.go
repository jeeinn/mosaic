package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"mosaic/adapters/orm"
	queueadapter "mosaic/adapters/queue"
	appgov "mosaic/application/governance"
	appid "mosaic/application/identity"
	"mosaic/application/ports"
	"mosaic/application/system"
	appten "mosaic/application/tenancy"
	domgov "mosaic/domain/governance"
)

// Services wires application services to concrete framework adapters.
type Services struct {
	Tx          ports.TxManager
	Clock       ports.Clock
	Jobs        ports.JobDispatcher
	Workflows   ports.WorkflowEnginePort
	Idempotency domgov.IdempotencyRepository
	System      *system.Service
	Governance  *appgov.Service
	Identity    *appid.Service
	Tenancy     *appten.Service
}

func New(env *config.Env, app *laravel.App) Services {
	tx := orm.TxManager{}
	clock := orm.SystemClock{}
	hasher := orm.BcryptPasswordHasher{}
	userRepo := orm.UserRepository{}
	tenancyRepo := orm.TenancyRepository{}
	secretRepo := orm.SecretRepository{}
	eventRepo := orm.EventRepository{}
	auditRepo := orm.AuditLogRepository{}
	idemRepo := orm.IdempotencyRepository{}

	masterKey := env.String("SECRET_MASTER_KEY", "")
	if masterKey == "" {
		masterKey = env.String("APP_KEY", "mosaic-dev-fallback-key")
	}
	cipher, err := domgov.NewAESGCMCipher(masterKey, 1)
	if err != nil {
		panic(err)
	}

	govSvc := appgov.NewService(tx, clock, cipher, secretRepo, eventRepo, auditRepo)
	idSvc := appid.NewService(tx, clock, hasher, userRepo, tenancyRepo, govSvc)
	tenSvc := appten.NewService(tx, clock, tenancyRepo, userRepo, govSvc)

	return Services{
		Tx:          tx,
		Clock:       clock,
		Jobs:        queueadapter.JobDispatcher{},
		Workflows:   queueadapter.WorkflowEngine{},
		Idempotency: idemRepo,
		System:      system.NewService(clock),
		Governance:  govSvc,
		Identity:    idSvc,
		Tenancy:     tenSvc,
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
