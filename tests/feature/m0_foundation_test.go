package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"go.laravel.com/db"

	migrationadapter "mosaic/adapters/migration"
	"mosaic/tests"
)

func TestM0OverviewPageAndRequestID(t *testing.T) {
	client := tests.New(t)

	res := client.Get("/").AssertOK()
	reqID := res.Header.Get("X-Request-ID")
	if !strings.HasPrefix(reqID, "req_") {
		t.Fatalf("expected generated req_ X-Request-ID header, got %q", reqID)
	}

	res.AssertInertia("Overview")
}

func TestM0APIv1EnvelopeAndRequestIDPropagation(t *testing.T) {
	client := tests.New(t)

	res := client.GetJSON("/api/v1/health").AssertOK()
	var env struct {
		Code      int               `json:"code"`
		Message   string            `json:"message"`
		Data      map[string]string `json:"data"`
		RequestID string            `json:"request_id"`
	}
	if err := json.Unmarshal([]byte(res.Body), &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if env.Code != 0 || env.Message != "ok" || env.Data["status"] != "ok" {
		t.Fatalf("unexpected health envelope: %+v", env)
	}
	if !strings.HasPrefix(env.RequestID, "req_") || env.RequestID != res.Header.Get("X-Request-ID") {
		t.Fatalf("request_id mismatch: body=%q header=%q", env.RequestID, res.Header.Get("X-Request-ID"))
	}

	infoRes := client.GetJSON("/api/v1/system/info").AssertOK()
	if !strings.Contains(infoRes.Body, `"milestone":"M0"`) {
		t.Fatalf("expected M0 milestone in /api/v1/system/info, got: %s", infoRes.Body)
	}
}

func TestM0AppendOnlyTriggerAdapterOnSQLite(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	_, err := db.Exec(ctx, `CREATE TABLE m0_test_ledger (id TEXT PRIMARY KEY, val TEXT NOT NULL)`)
	if err != nil {
		t.Fatalf("create table: %v", err)
	}
	if err := migrationadapter.CreateAppendOnlyTriggers(ctx, "m0_test_ledger"); err != nil {
		t.Fatalf("create triggers: %v", err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO m0_test_ledger (id, val) VALUES (?, ?)`, "aud_1", "v1"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE m0_test_ledger SET val = 'v2' WHERE id = 'aud_1'`); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
		t.Fatalf("expected append_only_violation on UPDATE, got %v", err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM m0_test_ledger WHERE id = 'aud_1'`); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
		t.Fatalf("expected append_only_violation on DELETE, got %v", err)
	}
}
