package ports

import (
	"context"
	"time"
)

// TxManager abstracts database transaction boundaries so application services never import ORM types
// (Port 1 of 4: ORM / Repository — ARCHITECTURE.md §3.1).
type TxManager interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// JobDispatcher abstracts asynchronous queue dispatch
// (Port 3 of 4: Queue & Durable Workflow — ARCHITECTURE.md §3.1).
type JobDispatcher interface {
	Dispatch(ctx context.Context, job any) (string, error)
}

// WorkflowEnginePort decouples Mosaic business Workflow from Laravel Go Durable Workflow.
type WorkflowEnginePort interface {
	Start(ctx context.Context, workflow any) (string, error)
	Cancel(ctx context.Context, runID string, reason string) (bool, error)
}

// Clock provides UTC timestamps for deterministic testing and cross-DB compatibility.
type Clock interface {
	NowUTC() time.Time
}

// PasswordHasher abstracts password hashing (bcrypt) without leaking framework packages into application/.
type PasswordHasher interface {
	Make(ctx context.Context, plain string) (string, error)
	Check(plain, hashed string) bool
}
