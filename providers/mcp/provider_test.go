package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"mosaic/domain/agent"
	"mosaic/domain/tenancy"
	"mosaic/runtime/policy"
)

func TestMCPProviderDiscoverExecuteAndPolicyGuard(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "tools/list":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"result": map[string]any{
					"tools": []map[string]any{
						{
							"name":        "lookup",
							"description": "Look up a key",
							"inputSchema": map[string]any{
								"type":     "object",
								"required": []string{"key"},
							},
						},
						{
							"name":        "fail_tool",
							"description": "Always returns isError",
							"inputSchema": map[string]any{"type": "object"},
						},
					},
				},
			})
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			if p.Name == "fail_tool" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"result": map[string]any{
						"isError": true,
						"content": []map[string]any{{"type": "text", "text": "upstream failure"}},
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": "val:" + p.Arguments["key"].(string)}},
				},
			})
		}
	}))
	defer srv.Close()

	prov, err := NewProvider(Config{
		ServerName:            "demo",
		Endpoint:              srv.URL,
		Timeout:               5 * time.Second,
		AllowPrivateEndpoints: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	discovered, err := prov.Discover(ctx)
	if err != nil || len(discovered) != 2 {
		t.Fatalf("expected 2 discovered tools, got %d err=%v", len(discovered), err)
	}

	// PolicyEngine allows only mcp.demo.lookup
	pe := policy.NewEngine()
	pol := agent.Policies{AllowedTools: []string{"mcp.demo.lookup"}}
	lookupTool := prov.BuildForRun("ws", "prj", "run", "exe", "title")[0]
	failTool := prov.BuildForRun("ws", "prj", "run", "exe", "title")[1]

	if err := pe.Authorize(pol, lookupTool.Spec(), map[string]any{"key": "alpha"}); err != nil {
		t.Fatalf("expected lookup tool to be authorized: %v", err)
	}
	if err := pe.Authorize(pol, failTool.Spec(), map[string]any{}); !errors.Is(err, policy.ErrToolNotAllowed) {
		t.Fatalf("expected unauthorized MCP tool to be blocked by PolicyEngine, got %v", err)
	}

	// Execute authorized tool
	tc := tenancy.TenantContext{OrganizationID: "org_1"}
	out, err := lookupTool.Execute(ctx, tc, map[string]any{"key": "alpha"})
	if err != nil || out != "val:alpha" {
		t.Fatalf("unexpected lookup output %q err=%v", out, err)
	}

	// Execute tool returning isError
	if _, err := failTool.Execute(ctx, tc, map[string]any{}); err == nil || !strings.Contains(err.Error(), "upstream failure") {
		t.Fatalf("expected upstream failure error, got %v", err)
	}
}

func TestMCPProviderSSRFAndTimeoutGuards(t *testing.T) {
	// 1. SSRF guard blocks localhost, metadata IP, private IP, and non-http schemes
	for _, bad := range []string{
		"http://127.0.0.1:8080/mcp",
		"http://localhost:3000/mcp",
		"http://169.254.169.254/latest/meta-data",
		"http://10.0.0.5/mcp",
		"file:///etc/passwd",
	} {
		if _, err := NewProvider(Config{ServerName: "bad", Endpoint: bad}); err == nil {
			t.Fatalf("expected SSRF endpoint %q to be rejected", bad)
		}
	}

	// 2. Timeout guard aborts slow MCP server
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer slow.Close()

	prov, err := NewProvider(Config{
		ServerName:            "slow",
		Endpoint:              slow.URL,
		Timeout:               30 * time.Millisecond,
		AllowPrivateEndpoints: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prov.Discover(context.Background()); err == nil {
		t.Fatal("expected slow MCP server to time out")
	}
}
