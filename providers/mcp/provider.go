package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

const (
	defaultMCPTimeout      = 15 * time.Second
	maxMCPResponseBytes    = 64 * 1024
)

// Config configures a remote MCP JSON-RPC 2.0 HTTP server (V1.3-T1).
type Config struct {
	ServerName            string
	Endpoint              string
	BearerToken           string // optional, never logged
	Timeout               time.Duration
	AllowPrivateEndpoints bool // false in production (SSRF guard); true only for local tests
}

// Provider implements domain/runtime.ToolProvider backed by an MCP HTTP server.
type Provider struct {
	cfg    Config
	client *http.Client
	tools  []domrt.Tool
}

var _ domrt.ToolProvider = (*Provider)(nil)

func NewProvider(cfg Config) (*Provider, error) {
	cfg.ServerName = strings.TrimSpace(cfg.ServerName)
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	if cfg.ServerName == "" {
		return nil, fmt.Errorf("%w: mcp server_name is required", shared.ErrInvalidArgument)
	}
	if err := validateEndpoint(cfg.Endpoint, cfg.AllowPrivateEndpoints); err != nil {
		return nil, err
	}
	to := cfg.Timeout
	if to <= 0 {
		to = defaultMCPTimeout
	}
	cfg.Timeout = to
	return &Provider{
		cfg:    cfg,
		client: &http.Client{Timeout: to},
	}, nil
}

func (p *Provider) Name() string {
	return "mcp:" + p.cfg.ServerName
}

// Discover fetches tools from the MCP server via JSON-RPC 2.0 `tools/list`.
func (p *Provider) Discover(ctx context.Context) ([]domrt.Tool, error) {
	var result struct {
		Tools []struct {
			Name        string         `json:"name"`
			Description string         `json:"description"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := p.rpcCall(ctx, "tools/list", map[string]any{}, &result); err != nil {
		return nil, err
	}
	out := make([]domrt.Tool, 0, len(result.Tools))
	for _, item := range result.Tools {
		if strings.TrimSpace(item.Name) == "" {
			continue
		}
		var reqFields []string
		if rawReq, ok := item.InputSchema["required"].([]any); ok {
			for _, f := range rawReq {
				if s, ok := f.(string); ok && s != "" {
					reqFields = append(reqFields, s)
				}
			}
		}
		namespaced := fmt.Sprintf("mcp.%s.%s", p.cfg.ServerName, item.Name)
		out = append(out, remoteTool{
			provider:   p,
			remoteName: item.Name,
			spec: domrt.ToolSpec{
				Name:               namespaced,
				Description:        item.Description,
				InputSchema:        item.InputSchema,
				RequiredFields:     reqFields,
				RequiredPermission: namespaced,
				Timeout:            p.cfg.Timeout,
			},
		})
	}
	p.tools = out
	return out, nil
}

func (p *Provider) BuildForRun(_, _, _, _ string) []domrt.Tool {
	cp := make([]domrt.Tool, len(p.tools))
	copy(cp, p.tools)
	return cp
}

type remoteTool struct {
	provider   *Provider
	remoteName string
	spec       domrt.ToolSpec
}

func (t remoteTool) Spec() domrt.ToolSpec { return t.spec }

func (t remoteTool) Execute(ctx context.Context, tc tenancy.TenantContext, args map[string]any) (string, error) {
	if strings.TrimSpace(tc.OrganizationID) == "" {
		return "", shared.ErrForbidden
	}
	if args == nil {
		args = map[string]any{}
	}
	var res struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	err := t.provider.rpcCall(ctx, "tools/call", map[string]any{
		"name":      t.remoteName,
		"arguments": args,
	}, &res)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(res.Content))
	for _, c := range res.Content {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	joined := strings.Join(parts, "\n")
	if res.IsError {
		if joined == "" {
			joined = "mcp tool returned error"
		}
		return "", fmt.Errorf("mcp %s: %s", t.spec.Name, joined)
	}
	return joined, nil
}

func (p *Provider) rpcCall(ctx context.Context, method string, params any, out any) error {
	reqCtx, cancel := context.WithTimeout(ctx, p.cfg.Timeout)
	defer cancel()

	bodyBytes, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, p.cfg.Endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if p.cfg.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.BearerToken)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	limited := io.LimitReader(resp.Body, maxMCPResponseBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return err
	}
	if len(raw) > maxMCPResponseBytes {
		return fmt.Errorf("mcp response exceeded %d bytes", maxMCPResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("mcp http status %d", resp.StatusCode)
	}

	var envelope struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("mcp invalid json-rpc response: %w", err)
	}
	if envelope.Error != nil {
		return fmt.Errorf("mcp rpc error %d: %s", envelope.Error.Code, envelope.Error.Message)
	}
	if out != nil && len(envelope.Result) > 0 {
		if err := json.Unmarshal(envelope.Result, out); err != nil {
			return fmt.Errorf("mcp invalid result payload: %w", err)
		}
	}
	return nil
}

func validateEndpoint(rawURL string, allowPrivate bool) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("%w: mcp endpoint must be a valid http(s) URL", shared.ErrInvalidArgument)
	}
	if allowPrivate {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return fmt.Errorf("%w: private/localhost MCP endpoint blocked", shared.ErrForbidden)
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("%w: private IP MCP endpoint blocked", shared.ErrForbidden)
		}
	}
	return nil
}
