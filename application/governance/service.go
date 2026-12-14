package governance

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"mosaic/application/ports"
	domgov "mosaic/domain/governance"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type CreateSecretInput struct {
	Name         string
	ProviderType string
	Plaintext    string
}

type Service struct {
	tx        ports.TxManager
	clock     ports.Clock
	cipher    domgov.SecretCipher
	secrets   domgov.SecretRepository
	events    domgov.EventRepository
	audits    domgov.AuditLogRepository
	quotas    domgov.QuotaRepository
	inspector domgov.IntegrityCheckRepository
	webhooks  domgov.WebhookRepository
	webhookIO domgov.WebhookSender
	jobs      ports.JobDispatcher
	inspJob   ports.IntegrityInspectionJobFactory
}

func NewService(
	tx ports.TxManager,
	clock ports.Clock,
	cipher domgov.SecretCipher,
	secrets domgov.SecretRepository,
	events domgov.EventRepository,
	audits domgov.AuditLogRepository,
) *Service {
	return &Service{
		tx:      tx,
		clock:   clock,
		cipher:  cipher,
		secrets: secrets,
		events:  events,
		audits:  audits,
	}
}

func (s *Service) CreateSecret(ctx context.Context, tc tenancy.TenantContext, in CreateSecretInput) (domgov.SecretSummaryDTO, error) {
	if !tc.Role.CanManageSecrets() {
		return domgov.SecretSummaryDTO{}, shared.ErrForbidden
	}
	name := strings.TrimSpace(in.Name)
	provider := strings.TrimSpace(strings.ToLower(in.ProviderType))
	plain := in.Plaintext
	// Keep PEM trailing newlines (OpenSSH); trim only non-key secrets.
	if strings.Contains(plain, "-----BEGIN") {
		plain = strings.TrimLeft(plain, " \t\r\n")
		if !strings.HasSuffix(plain, "\n") {
			plain += "\n"
		}
	} else {
		plain = strings.TrimSpace(plain)
	}
	if name == "" || provider == "" || plain == "" {
		return domgov.SecretSummaryDTO{}, fmt.Errorf("%w: name, provider_type, and secret value are required", shared.ErrInvalidArgument)
	}

	ct, nonce, keyVer, err := s.cipher.Encrypt(plain)
	if err != nil {
		return domgov.SecretSummaryDTO{}, err
	}

	now := s.clock.NowUTC()
	sec := domgov.Secret{
		ID:              shared.NewID(shared.PrefixSecret),
		OrganizationID:  tc.OrganizationID,
		Name:            name,
		Scope:           "organization",
		ProviderType:    provider,
		CiphertextB64:   ct,
		NonceB64:        nonce,
		KeyVersion:      keyVer,
		MaskedPreview:   domgov.MaskSecret(plain),
		Status:          domgov.SecretStatusActive,
		CreatedByUserID: tc.UserID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}

	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.secrets.Create(txCtx, tc, sec); err != nil {
			return err
		}
		return s.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "secret.created", "secret", sec.ID, "success", tc.RequestID, map[string]any{
			"name":          sec.Name,
			"provider_type": sec.ProviderType,
		})
	})
	if err != nil {
		return domgov.SecretSummaryDTO{}, err
	}
	return sec.ToSummaryDTO(), nil
}

func (s *Service) ListSecrets(ctx context.Context, tc tenancy.TenantContext) ([]domgov.SecretSummaryDTO, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	list, err := s.secrets.List(ctx, tc)
	if err != nil {
		return nil, err
	}
	out := make([]domgov.SecretSummaryDTO, 0, len(list))
	for _, sec := range list {
		out = append(out, sec.ToSummaryDTO())
	}
	return out, nil
}

// RequireActiveSecret validates tenant-scoped active secret for bindings (e.g. project_repos.secret_id).
func (s *Service) RequireActiveSecret(ctx context.Context, tc tenancy.TenantContext, secretID string) error {
	id := strings.TrimSpace(secretID)
	if id == "" {
		return fmt.Errorf("%w: secret_id is required", shared.ErrInvalidArgument)
	}
	sec, err := s.secrets.FindByID(ctx, tc, id)
	if err != nil {
		return err
	}
	if sec.Status != domgov.SecretStatusActive {
		return fmt.Errorf("%w: secret is not active", shared.ErrInvalidArgument)
	}
	return nil
}

func (s *Service) RevokeSecret(ctx context.Context, tc tenancy.TenantContext, secretID string) (domgov.SecretSummaryDTO, error) {
	if !tc.Role.CanManageSecrets() {
		return domgov.SecretSummaryDTO{}, shared.ErrForbidden
	}
	now := s.clock.NowUTC()
	var updated domgov.Secret
	err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.secrets.Revoke(txCtx, tc, secretID, now); err != nil {
			return err
		}
		var err error
		updated, err = s.secrets.FindByID(txCtx, tc, secretID)
		if err != nil {
			return err
		}
		return s.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "secret.revoked", "secret", secretID, "success", tc.RequestID, map[string]any{
			"status": string(domgov.SecretStatusRevoked),
		})
	})
	if err != nil {
		return domgov.SecretSummaryDTO{}, err
	}
	return updated.ToSummaryDTO(), nil
}

// RecordEvent appends a system or product telemetry event to events (NEVER audit_logs; DOMAIN-MODEL.md §4.2).
func (s *Service) RecordEvent(ctx context.Context, tc tenancy.TenantContext, eventType string, payload map[string]any) (domgov.Event, error) {
	if strings.TrimSpace(eventType) == "" {
		return domgov.Event{}, fmt.Errorf("%w: event_type is required", shared.ErrInvalidArgument)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	_, canonical, err := shared.PayloadHash(payload)
	if err != nil {
		return domgov.Event{}, err
	}
	reqID := tc.RequestID
	if reqID == "" {
		reqID = tenancy.RequestIDFromContext(ctx)
	}
	evt := domgov.Event{
		ID:             shared.NewID(shared.PrefixEvent),
		OrganizationID: tc.OrganizationID,
		EventType:      eventType,
		ActorUserID:    tc.UserID,
		RequestID:      reqID,
		PayloadJSON:    string(canonical),
		OccurredAt:     s.clock.NowUTC(),
	}
	if err := s.events.Append(ctx, evt); err != nil {
		return domgov.Event{}, err
	}
	return evt, nil
}

// AppendAuditLog writes an immutable, SHA-256 hashed audit entry protected by DB Append-Only triggers.
func (s *Service) AppendAuditLog(
	ctx context.Context,
	orgID string,
	actorUserID string,
	action string,
	targetType string,
	targetID string,
	result string,
	requestID string,
	payload map[string]any,
) error {
	if payload == nil {
		payload = map[string]any{}
	}
	if requestID == "" {
		requestID = tenancy.RequestIDFromContext(ctx)
	}
	now := s.clock.NowUTC()
	hashInput := map[string]any{
		"organization_id": orgID,
		"actor_user_id":   actorUserID,
		"action":          action,
		"target_type":     targetType,
		"target_id":       targetID,
		"result":          result,
		"request_id":      requestID,
		"payload":         payload,
		"created_at":      now.Format("2006-01-02T15:04:05.000Z"),
	}
	payloadHash, _, err := shared.PayloadHash(hashInput)
	if err != nil {
		return err
	}
	_, canonicalPayload, err := shared.PayloadHash(payload)
	if err != nil {
		return err
	}
	entry := domgov.AuditLog{
		ID:             shared.NewID(shared.PrefixAuditLog),
		OrganizationID: orgID,
		ActorUserID:    actorUserID,
		Action:         action,
		TargetType:     targetType,
		TargetID:       targetID,
		Result:         result,
		RequestID:      requestID,
		PayloadJSON:    string(canonicalPayload),
		PayloadHash:    payloadHash,
		CreatedAt:      now,
	}
	return s.audits.Append(ctx, entry)
}

func (s *Service) ListAuditLogs(ctx context.Context, tc tenancy.TenantContext, cursor string, limit int) ([]domgov.AuditLog, string, bool, error) {
	if !tc.Role.CanViewAuditLogs() {
		return nil, "", false, shared.ErrForbidden
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	return s.audits.List(ctx, tc, cursor, limit)
}

func (s *Service) WithWebhooks(repo domgov.WebhookRepository) {
	s.webhooks = repo
}

type CreateWebhookInput struct {
	URL          string
	SecretID     string
	Events       []string
	AllowPrivate bool // test-only SSRF bypass
}

func webhookDTO(ep domgov.WebhookEndpoint) (domgov.WebhookEndpointDTO, error) {
	var events []string
	if ep.EventsJSON != "" {
		if err := json.Unmarshal([]byte(ep.EventsJSON), &events); err != nil {
			return domgov.WebhookEndpointDTO{}, err
		}
	}
	if events == nil {
		events = []string{}
	}
	return domgov.WebhookEndpointDTO{
		ID:        ep.ID,
		URL:       ep.URL,
		SecretID:  ep.SecretID,
		Events:    events,
		Status:    ep.Status,
		CreatedAt: ep.CreatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
		UpdatedAt: ep.UpdatedAt.UTC().Format("2006-01-02T15:04:05.000Z"),
	}, nil
}

func (s *Service) CreateWebhookEndpoint(ctx context.Context, tc tenancy.TenantContext, in CreateWebhookInput) (domgov.WebhookEndpointDTO, error) {
	if !tc.Role.CanManageSecrets() {
		return domgov.WebhookEndpointDTO{}, shared.ErrForbidden
	}
	if s.webhooks == nil {
		return domgov.WebhookEndpointDTO{}, fmt.Errorf("%w: webhook repository not configured", shared.ErrInvalidArgument)
	}
	url := strings.TrimSpace(in.URL)
	secretID := strings.TrimSpace(in.SecretID)
	if url == "" || secretID == "" || len(in.Events) == 0 {
		return domgov.WebhookEndpointDTO{}, fmt.Errorf("%w: url, secret_id, and events are required", shared.ErrInvalidArgument)
	}
	if err := s.webhookIO.ValidatePublicURL(url, in.AllowPrivate); err != nil {
		return domgov.WebhookEndpointDTO{}, fmt.Errorf("%w: %v", shared.ErrForbidden, err)
	}
	sec, err := s.secrets.FindByID(ctx, tc, secretID)
	if err != nil {
		return domgov.WebhookEndpointDTO{}, err
	}
	if sec.Status != domgov.SecretStatusActive {
		return domgov.WebhookEndpointDTO{}, fmt.Errorf("%w: webhook secret is not active", shared.ErrInvalidArgument)
	}
	events := make([]string, 0, len(in.Events))
	for _, e := range in.Events {
		e = strings.TrimSpace(e)
		if e != "" {
			events = append(events, e)
		}
	}
	eventsRaw, err := json.Marshal(events)
	if err != nil {
		return domgov.WebhookEndpointDTO{}, err
	}
	eventsJSON := string(eventsRaw)
	now := s.clock.NowUTC()
	ep := domgov.WebhookEndpoint{
		ID:             shared.NewID(shared.PrefixWebhook),
		OrganizationID: tc.OrganizationID,
		URL:            url,
		SecretID:       secretID,
		EventsJSON:     eventsJSON,
		Status:         domgov.WebhookStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	err = s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.webhooks.Create(txCtx, tc, ep); err != nil {
			return err
		}
		return s.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "webhook.created", "webhook_endpoint", ep.ID, "success", tc.RequestID, map[string]any{
			"url":    ep.URL,
			"events": events,
		})
	})
	if err != nil {
		return domgov.WebhookEndpointDTO{}, err
	}
	return webhookDTO(ep)
}

func (s *Service) ListWebhookEndpoints(ctx context.Context, tc tenancy.TenantContext) ([]domgov.WebhookEndpointDTO, error) {
	if !tc.Role.CanRead() {
		return nil, shared.ErrForbidden
	}
	if s.webhooks == nil {
		return []domgov.WebhookEndpointDTO{}, nil
	}
	list, err := s.webhooks.List(ctx, tc)
	if err != nil {
		return nil, err
	}
	out := make([]domgov.WebhookEndpointDTO, 0, len(list))
	for _, ep := range list {
		dto, err := webhookDTO(ep)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, nil
}

func (s *Service) DeleteWebhookEndpoint(ctx context.Context, tc tenancy.TenantContext, id string) error {
	if !tc.Role.CanManageSecrets() {
		return shared.ErrForbidden
	}
	if s.webhooks == nil {
		return shared.ErrNotFound
	}
	return s.tx.WithinTx(ctx, func(txCtx context.Context) error {
		if err := s.webhooks.Delete(txCtx, tc, id); err != nil {
			return err
		}
		return s.AppendAuditLog(txCtx, tc.OrganizationID, tc.UserID, "webhook.deleted", "webhook_endpoint", id, "success", tc.RequestID, nil)
	})
}

// ListActiveWebhooksForDispatch is used by Orchestrator (no RBAC beyond tenant scope).
func (s *Service) ListActiveWebhooksForDispatch(ctx context.Context, tc tenancy.TenantContext) ([]domgov.WebhookEndpoint, error) {
	if s.webhooks == nil {
		return nil, nil
	}
	list, err := s.webhooks.List(ctx, tc)
	if err != nil {
		return nil, err
	}
	out := make([]domgov.WebhookEndpoint, 0, len(list))
	for _, ep := range list {
		if ep.Status == domgov.WebhookStatusActive {
			out = append(out, ep)
		}
	}
	return out, nil
}

// DecryptSecretPlain returns plaintext for server-side signing only; never expose via API.
func (s *Service) DecryptSecretPlain(ctx context.Context, tc tenancy.TenantContext, secretID string) (string, error) {
	sec, err := s.secrets.FindByID(ctx, tc, secretID)
	if err != nil {
		return "", err
	}
	if sec.Status != domgov.SecretStatusActive {
		return "", fmt.Errorf("%w: secret is not active", shared.ErrInvalidArgument)
	}
	return s.cipher.Decrypt(sec.CiphertextB64, sec.NonceB64, sec.KeyVersion)
}

// WithWebhookSender injects the outbound webhook Port (ARCHITECTURE.md §3.4).
func (s *Service) WithWebhookSender(sender domgov.WebhookSender) { s.webhookIO = sender }

// WithInspectionJobQueue injects the queue Port used to run integrity sweeps in the background
// (ARCHITECTURE.md §7.2, V1.5-S3).
func (s *Service) WithInspectionJobQueue(dispatcher ports.JobDispatcher, factory ports.IntegrityInspectionJobFactory) {
	s.jobs = dispatcher
	s.inspJob = factory
}
