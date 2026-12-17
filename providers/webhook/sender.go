package webhook

import (
	"context"
	"os"
)

// Sender adapts the package-level webhook helpers to domain/governance.WebhookSender.
// The MOSAIC_ALLOW_PRIVATE_WEBHOOK environment switch is read here, inside the provider, so
// application/ only deals with the per-endpoint business flag (ARCHITECTURE.md §3.4, ADR-012).
type Sender struct{}

// NewSender returns the Port implementation wired in services/services.go.
func NewSender() Sender { return Sender{} }

func (Sender) ValidatePublicURL(rawURL string, allowPrivate bool) error {
	return ValidatePublicURL(rawURL, allowPrivate || allowPrivateByEnv())
}

func (Sender) Dispatch(ctx context.Context, endpointURL, secretPlain, event, idempotencyKey string, body []byte, allowPrivate bool) error {
	return Dispatch(ctx, endpointURL, secretPlain, event, idempotencyKey, body, allowPrivate || allowPrivateByEnv())
}

func allowPrivateByEnv() bool { return os.Getenv("MOSAIC_ALLOW_PRIVATE_WEBHOOK") == "1" }
