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

// MessageError carries a stable localization key and format arguments alongside the
// sentinel error so the HTTP adapter can return a localized user-facing message.
type MessageError struct {
	Err  error
	Key  string
	Args []any
}

func (e *MessageError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Key
}

func (e *MessageError) Unwrap() error { return e.Err }

// NewMessageError wraps a sentinel error with a localization key and optional format args.
func NewMessageError(err error, key string, args ...any) error {
	return &MessageError{Err: err, Key: key, Args: args}
}
