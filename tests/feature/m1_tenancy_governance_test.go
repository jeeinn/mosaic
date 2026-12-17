package feature_test

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	inertiaadapter "mosaic/adapters/inertia"
	"mosaic/bootstrap"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	"mosaic/services"
	"mosaic/tests"
)

type apiEnvelope struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	RequestID string          `json:"request_id"`
}

func decodeEnv(t *testing.T, body string) apiEnvelope {
	t.Helper()
	var env apiEnvelope
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatalf("decode envelope failed: %v\nbody=%s", err, body)
	}
	return env
}

// assertArtifactNameShape checks the canonical naming rule:
// report-{YYYYmmdd_HHiiss}-<主题段名>.md / patch-...-<seg>.patch(.diff).
func assertArtifactNameShape(t *testing.T, name, wantPrefix string) {
	t.Helper()
	re := regexp.MustCompile(`^` + regexp.QuoteMeta(wantPrefix) + `-\d{8}_\d{6}-.+\.[A-Za-z]+$`)
	if !re.MatchString(name) {
		t.Fatalf("artifact name %q does not match %s-{YYYYmmdd_HHiiss}-<seg>.<ext>", name, wantPrefix)
	}
}

type authPayload struct {
	User struct {
		ID    string `json:"id"`
		Email string `json:"email"`
	} `json:"user"`
	Bootstrap struct {
		DefaultOrganizationID string `json:"default_organization_id"`
		DefaultWorkspaceID    string `json:"default_workspace_id"`
		DefaultProjectID      string `json:"default_project_id"`
		DefaultTeamID         string `json:"default_team_id"`
		DefaultAgentID        string `json:"default_agent_id"`
	} `json:"bootstrap"`
}

func registerUser(t *testing.T, client *laraveltest.Client, name, email, password string) authPayload {
	t.Helper()
	res := client.PostJSON("/api/v1/auth/register", map[string]string{
		"name":     name,
		"email":    email,
		"password": password,
	}).AssertStatus(http.StatusCreated)
	env := decodeEnv(t, res.Body)
	if env.Code != 0 {
		t.Fatalf("register failed: %+v", env)
	}
	var out authPayload
	if err := json.Unmarshal(env.Data, &out); err != nil {
		t.Fatalf("unmarshal auth payload: %v", err)
	}
	return out
}

func TestM1AutoProvisionAndConcurrentIdempotency(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	// 1. Standard register triggers zero-config auto-provision
	alice := registerUser(t, client, "Alice", "alice@mosaic.dev", "password123")
	if !strings.HasPrefix(alice.User.ID, "usr_") ||
		!strings.HasPrefix(alice.Bootstrap.DefaultOrganizationID, "org_") ||
		!strings.HasPrefix(alice.Bootstrap.DefaultWorkspaceID, "ws_") ||
		!strings.HasPrefix(alice.Bootstrap.DefaultProjectID, "prj_") ||
		!strings.HasPrefix(alice.Bootstrap.DefaultTeamID, "tm_") ||
		!strings.HasPrefix(alice.Bootstrap.DefaultAgentID, "agt_") {
		t.Fatalf("unexpected auto-provision prefixed IDs: %+v", alice)
	}

	// 2. Concurrent idempotency test against a real file-backed SQLite WAL database
	// (no RefreshDatabase outer tx wrapper, so 10 goroutines execute real concurrent DB transactions)
	dbPath := filepath.ToSlash(filepath.Join(t.TempDir(), "race.sqlite"))
	raceClient := laraveltest.New(t, bootstrap.Options(), laraveltest.Env(map[string]string{
		"APP_ENV":              "testing",
		"APP_DEBUG":            "true",
		"DATABASE_URL":         "sqlite:" + dbPath,
		"DB_MAX_CONNECTIONS":   "1",
		"BCRYPT_ROUNDS":        "4",
		"BROADCAST_CONNECTION": "discard",
		"CACHE_STORE":          "memory",
		"INERTIA_SSR":          "false",
		"OTEL_SDK_DISABLED":    "true",
		"QUEUE_CONNECTION":     "sync",
		"SESSION_DRIVER":       "memory",
		"WORKFLOW_STORE":       "memory",
	}))
	raceClient.Command("migrate").AssertSuccessful()
	raceCtx := raceClient.Context()

	now := time.Now().UTC()
	raceUser := tenancy.User{
		ID:           shared.NewID(shared.PrefixUser),
		Name:         "ConcurrentUser",
		Email:        "race@mosaic.dev",
		PasswordHash: "$2y$04$placeholderhashplaceholderhashplaceholde",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if _, err := db.Exec(raceCtx,
		`INSERT INTO users (id, name, email, password, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		raceUser.ID, raceUser.Name, raceUser.Email, raceUser.PasswordHash,
		now.Format("2006-01-02T15:04:05.000Z"), now.Format("2006-01-02T15:04:05.000Z")); err != nil {
		t.Fatalf("insert race user: %v", err)
	}

	idSvc := services.From(raceCtx).Identity
	const goroutines = 10
	results := make([]tenancy.BootstrapState, goroutines)
	errs := make([]error, goroutines)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			results[idx], errs[idx] = idSvc.EnsureAutoProvision(raceCtx, raceUser)
		}(i)
	}
	close(start)
	wg.Wait()

	firstOrg := results[0].DefaultOrganizationID
	for i := 0; i < goroutines; i++ {
		if errs[i] != nil {
			t.Fatalf("goroutine %d error: %v", i, errs[i])
		}
		if results[i].DefaultOrganizationID != firstOrg || firstOrg == "" {
			t.Fatalf("goroutine %d returned mismatched org: %q vs %q", i, results[i].DefaultOrganizationID, firstOrg)
		}
	}

	orgCount, err := db.SelectOne[int64](raceCtx, `SELECT COUNT(*) FROM organizations WHERE created_by_user_id = ?`, raceUser.ID)
	if err != nil {
		t.Fatalf("count orgs: %v", err)
	}
	if orgCount != 1 {
		t.Fatalf("expected exactly 1 default organization after 10 concurrent provisions, got %d", orgCount)
	}
	_ = ctx
}

func TestM1CrossTenantIsolationAC01(t *testing.T) {
	client := tests.New(t)

	// Register Tenant A and Tenant B (switch sessions cleanly)
	alice := registerUser(t, client, "Alice", "alice-iso@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	bob := registerUser(t, client, "Bob", "bob-iso@mosaic.dev", "password123")

	// Bob creates a secret in Org B
	client.PostJSON("/api/v1/secrets", map[string]string{
		"name":          "bob-openai",
		"provider_type": "openai",
		"value":         "sk-bob-secret-999999",
	}).AssertStatus(http.StatusCreated)

	// Switch back to Alice
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{
		"email":    "alice-iso@mosaic.dev",
		"password": "password123",
	}).AssertOK()

	// 1. Alice attempts to access Bob's Org via X-Organization-ID -> 403 CodeCrossTenantDenied (10004)
	for _, path := range []string{"/api/v1/workspaces", "/api/v1/projects", "/api/v1/secrets", "/api/v1/audit-logs"} {
		res := client.WithHeader(inertiaadapter.HeaderOrganizationID, bob.Bootstrap.DefaultOrganizationID).
			GetJSON(path).
			AssertStatus(http.StatusForbidden)
		env := decodeEnv(t, res.Body)
		if env.Code != inertiaadapter.CodeCrossTenantDenied {
			t.Fatalf("path %s: expected code %d, got %d (%s)", path, inertiaadapter.CodeCrossTenantDenied, env.Code, res.Body)
		}
	}

	// 2. Alice tries to create a Project in Org A referencing Bob's Workspace ID -> rejected by composite FK!
	res := client.WithHeader(inertiaadapter.HeaderOrganizationID, alice.Bootstrap.DefaultOrganizationID).
		PostJSON("/api/v1/projects", map[string]string{
			"workspace_id": bob.Bootstrap.DefaultWorkspaceID,
			"kind":         "research",
			"name":         "Cross-tenant hijack attempt",
		}).AssertStatus(http.StatusForbidden)
	env := decodeEnv(t, res.Body)
	if env.Code != inertiaadapter.CodeCrossTenantDenied {
		t.Fatalf("expected composite FK cross-tenant denial %d, got %d (%s)", inertiaadapter.CodeCrossTenantDenied, env.Code, res.Body)
	}
}

func TestM1SecretWhitelistDTOAC14AndRBAC(t *testing.T) {
	client := tests.New(t)

	// Register Owner + Viewer + Member
	owner := registerUser(t, client, "Owner", "owner-rbac@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	registerUser(t, client, "Viewer", "viewer-rbac@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	registerUser(t, client, "Member", "member-rbac@mosaic.dev", "password123")
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()

	// Owner logs in and adds Viewer & Member to Owner's org
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "owner-rbac@mosaic.dev", "password": "password123"}).AssertOK()
	client.PostJSON("/api/v1/members", map[string]string{"email": "viewer-rbac@mosaic.dev", "role": "viewer"}).AssertStatus(http.StatusCreated)
	client.PostJSON("/api/v1/members", map[string]string{"email": "member-rbac@mosaic.dev", "role": "member"}).AssertStatus(http.StatusCreated)

	// Owner creates Secret -> verify AC-14 strict whitelist DTO (no plaintext/ciphertext/nonce)
	rawSecret := "sk-live-very-sensitive-token-9a2f"
	secRes := client.PostJSON("/api/v1/secrets", map[string]string{
		"name":          "openai-main",
		"provider_type": "openai",
		"value":         rawSecret,
	}).AssertStatus(http.StatusCreated)
	if strings.Contains(secRes.Body, "very-sensitive-token") ||
		strings.Contains(secRes.Body, "ciphertext") ||
		strings.Contains(secRes.Body, "nonce") {
		t.Fatalf("AC-14 VIOLATION: secret create response leaked sensitive data: %s", secRes.Body)
	}
	if !strings.Contains(secRes.Body, `"masked_preview":"sk-***9a2f"`) {
		t.Fatalf("expected masked preview sk-***9a2f, got: %s", secRes.Body)
	}

	listRes := client.GetJSON("/api/v1/secrets").AssertOK()
	if strings.Contains(listRes.Body, "very-sensitive-token") || strings.Contains(listRes.Body, "ciphertext") {
		t.Fatalf("AC-14 VIOLATION: secret list leaked sensitive data: %s", listRes.Body)
	}

	// Viewer cannot create projects, secrets, or view audit logs
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "viewer-rbac@mosaic.dev", "password": "password123"}).AssertOK()
	client.WithHeader(inertiaadapter.HeaderOrganizationID, owner.Bootstrap.DefaultOrganizationID).
		PostJSON("/api/v1/secrets", map[string]string{"name": "bad", "provider_type": "openai", "value": "sk-1234567890"}).
		AssertStatus(http.StatusForbidden)
	client.WithHeader(inertiaadapter.HeaderOrganizationID, owner.Bootstrap.DefaultOrganizationID).
		PostJSON("/api/v1/projects", map[string]string{"workspace_id": owner.Bootstrap.DefaultWorkspaceID, "kind": "research", "name": "Nope"}).
		AssertStatus(http.StatusForbidden)
	client.WithHeader(inertiaadapter.HeaderOrganizationID, owner.Bootstrap.DefaultOrganizationID).
		GetJSON("/api/v1/audit-logs").
		AssertStatus(http.StatusForbidden)

	// Member CAN create project, CANNOT create secret or read audit logs
	client.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "member-rbac@mosaic.dev", "password": "password123"}).AssertOK()
	client.WithHeader(inertiaadapter.HeaderOrganizationID, owner.Bootstrap.DefaultOrganizationID).
		PostJSON("/api/v1/projects", map[string]string{"workspace_id": owner.Bootstrap.DefaultWorkspaceID, "kind": "research", "name": "Member Project"}).
		AssertStatus(http.StatusCreated)
	client.WithHeader(inertiaadapter.HeaderOrganizationID, owner.Bootstrap.DefaultOrganizationID).
		PostJSON("/api/v1/secrets", map[string]string{"name": "member-secret", "provider_type": "openai", "value": "sk-1234567890"}).
		AssertStatus(http.StatusForbidden)
}

func TestM1AppendOnlyTriggersEventSeparationAndIdempotency(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	user := registerUser(t, client, "Gov", "gov@mosaic.dev", "password123")

	// 1. Telemetry event goes to events (NOT audit_logs) with request_id
	evtRes := client.WithHeader(inertiaadapter.HeaderRequestID, "req_custom_trace_001").
		PostJSON("/api/v1/events", map[string]any{
			"event_type": "mission_intent",
			"payload":    map[string]any{"scene_type": "research"},
		}).AssertStatus(http.StatusCreated)
	if !strings.Contains(evtRes.Body, `"request_id":"req_custom_trace_001"`) {
		t.Fatalf("expected propagated request_id in event response: %s", evtRes.Body)
	}
	evtCount, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM events WHERE organization_id = ? AND event_type = 'mission_intent' AND request_id = 'req_custom_trace_001'`, user.Bootstrap.DefaultOrganizationID)
	if err != nil || evtCount != 1 {
		t.Fatalf("expected 1 telemetry event in events table, got %d (err=%v)", evtCount, err)
	}

	// 2. Append-Only triggers reject UPDATE and DELETE on audit_logs; append-only tables keep triggers
	if _, err := db.Exec(ctx, "UPDATE audit_logs SET organization_id = organization_id"); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
		t.Fatalf("expected append_only_violation on UPDATE audit_logs, got %v", err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM audit_logs"); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
		t.Fatalf("expected append_only_violation on DELETE audit_logs, got %v", err)
	}
	for _, tbl := range []string{"run_specs", "audit_logs"} {
		n, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'trigger' AND tbl_name = ? AND name LIKE 'trg_%append%' OR (type = 'trigger' AND tbl_name = ? AND name LIKE 'trg_%no_%')`, tbl, tbl)
		if err != nil || n < 1 {
			t.Fatalf("append-only triggers missing for %s: n=%d err=%v", tbl, n, err)
		}
	}

	// 3. Idempotency-Key deduplicates identical retries and rejects payload mismatch with 409/30002
	r1 := client.WithHeader(inertiaadapter.HeaderIdempotencyKey, "idem-ws-001").
		PostJSON("/api/v1/workspaces", map[string]string{"name": "Alpha WS"}).
		AssertStatus(http.StatusCreated)
	r2 := client.WithHeader(inertiaadapter.HeaderIdempotencyKey, "idem-ws-001").
		PostJSON("/api/v1/workspaces", map[string]string{"name": "Alpha WS"}).
		AssertStatus(http.StatusCreated)
	if r2.Header.Get("Idempotency-Replayed") != "true" || r1.Body != r2.Body {
		t.Fatalf("expected identical idempotent replay, r1=%s r2=%s hdr=%q", r1.Body, r2.Body, r2.Header.Get("Idempotency-Replayed"))
	}

	r3 := client.WithHeader(inertiaadapter.HeaderIdempotencyKey, "idem-ws-001").
		PostJSON("/api/v1/workspaces", map[string]string{"name": "Different Name"}).
		AssertStatus(http.StatusConflict)
	env3 := decodeEnv(t, r3.Body)
	if env3.Code != inertiaadapter.CodeIdempotencyConflict {
		t.Fatalf("expected code %d on payload mismatch, got %d", inertiaadapter.CodeIdempotencyConflict, env3.Code)
	}
}
