package shared

import "errors"

var (
	ErrNotFound               = errors.New("domain: resource not found")
	ErrInvalidArgument        = errors.New("domain: invalid argument")
	ErrInvalidStateTransition = errors.New("domain: invalid state transition")
	ErrStateConflict          = errors.New("domain: state conflict (CAS mismatch)")
	ErrUnauthorized           = errors.New("domain: unauthorized")
	ErrForbidden              = errors.New("domain: forbidden")
	ErrCrossTenantAccess      = errors.New("domain: cross-tenant access denied")
	ErrQuotaExceeded          = errors.New("domain: quota exceeded")
	ErrIdempotencyConflict    = errors.New("domain: idempotency key conflict")
	ErrIntegrityViolation     = errors.New("domain: integrity verification failed")
)
