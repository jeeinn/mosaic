package governance

import "context"

// WebhookSender is the Port for outbound webhook delivery, including the SSRF guard.
// Implementation lives in providers/webhook (ARCHITECTURE.md §3.4, ADR-012).
//
// allowPrivate is the per-endpoint business flag; the provider ORs it with the
// MOSAIC_ALLOW_PRIVATE_WEBHOOK environment switch, so application/ never reads env.
type WebhookSender interface {
	// ValidatePublicURL rejects non-public targets (scheme/port/private ranges) at creation time.
	ValidatePublicURL(rawURL string, allowPrivate bool) error
	// Dispatch signs and posts one event payload, honouring timeouts and size limits.
	Dispatch(ctx context.Context, endpointURL, secretPlain, event, idempotencyKey string, body []byte, allowPrivate bool) error
}
