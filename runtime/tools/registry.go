package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"mosaic/domain/mission"
	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

type Registry struct {
	tools map[string]domrt.Tool
	order []string
}

func NewRegistry(list ...domrt.Tool) *Registry {
	r := &Registry{tools: make(map[string]domrt.Tool, len(list))}
	for _, t := range list {
		r.Register(t)
	}
	return r
}

func (r *Registry) Register(t domrt.Tool) {
	name := t.Spec().Name
	if _, exists := r.tools[name]; !exists {
		r.order = append(r.order, name)
	}
	r.tools[name] = t
}

func (r *Registry) Get(name string) (domrt.Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) Specs() []domrt.ToolSpec {
	specs := make([]domrt.ToolSpec, 0, len(r.order))
	for _, name := range r.order {
		specs = append(specs, r.tools[name].Spec())
	}
	return specs
}

// --- Built-in Tool 1: project.documents.search ---

type ProjectDocumentsSearchTool struct {
	ProjectID string
	Docs      mission.DocumentRepository
}

func (t ProjectDocumentsSearchTool) Spec() domrt.ToolSpec {
	return domrt.ToolSpec{
		Name:               "project.documents.search",
		Description:        "Search documents within the current tenant project by keyword.",
		RequiredFields:     []string{"query"},
		RequiredPermission: "project.read",
		Timeout:            10 * time.Second,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Keyword to search for"},
			},
			"required": []string{"query"},
		},
	}
}

func (t ProjectDocumentsSearchTool) Execute(ctx context.Context, tc tenancy.TenantContext, args map[string]any) (string, error) {
	query, _ := args["query"].(string)
	docs, err := t.Docs.Search(ctx, tc, t.ProjectID, query, false, 10)
	if err != nil {
		return "", err
	}
	out := make([]map[string]string, 0, len(docs))
	for _, d := range docs {
		preview := d.Content
		if len(preview) > 200 {
			preview = preview[:200] + "..."
		}
		out = append(out, map[string]string{"id": d.ID, "title": d.Title, "preview": preview})
	}
	b, _ := json.Marshal(out)
	return string(b), nil
}

// --- Built-in Tool 2: project.documents.read ---

type ProjectDocumentsReadTool struct {
	Docs mission.DocumentRepository
}

func (t ProjectDocumentsReadTool) Spec() domrt.ToolSpec {
	return domrt.ToolSpec{
		Name:               "project.documents.read",
		Description:        "Read full content of a project document by ID within the active tenant.",
		RequiredFields:     []string{"document_id"},
		RequiredPermission: "project.read",
		Timeout:            10 * time.Second,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"document_id": map[string]any{"type": "string"},
			},
			"required": []string{"document_id"},
		},
	}
}

func (t ProjectDocumentsReadTool) Execute(ctx context.Context, tc tenancy.TenantContext, args map[string]any) (string, error) {
	docID, _ := args["document_id"].(string)
	doc, err := t.Docs.FindByID(ctx, tc, docID)
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(map[string]string{"id": doc.ID, "title": doc.Title, "content": doc.Content})
	return string(b), nil
}

// --- Built-in Tool: project.file.read (tenant/project sandbox) ---

type ProjectFileReadTool struct {
	WorkspaceID string
	ProjectID   string
	Storage     domrt.ArtifactStorage
}

func (t ProjectFileReadTool) Spec() domrt.ToolSpec {
	return domrt.ToolSpec{
		Name:               "project.file.read",
		Description:        "Read a text file inside the current project sandbox. Paths outside that directory are rejected.",
		RequiredFields:     []string{"path"},
		RequiredPermission: "project.read",
		Timeout:            10 * time.Second,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "Relative path inside the project sandbox"},
			},
			"required": []string{"path"},
		},
	}
}

func sandboxRel(raw string) (string, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if raw == "" || strings.HasPrefix(raw, "/") || strings.Contains(raw, "..") || strings.Contains(raw, ":") {
		return "", fmt.Errorf("project.file.read: path escapes the project sandbox")
	}
	clean := path.Clean(raw)
	if clean == "." || strings.HasPrefix(clean, "..") || strings.Contains(clean, ":") {
		return "", fmt.Errorf("project.file.read: path escapes the project sandbox")
	}
	return clean, nil
}

func (t ProjectFileReadTool) Execute(ctx context.Context, tc tenancy.TenantContext, args map[string]any) (string, error) {
	raw, _ := args["path"].(string)
	rel, err := sandboxRel(raw)
	if err != nil {
		return "", err
	}
	ws := t.WorkspaceID
	if ws == "" {
		ws = "default"
	}
	key := fmt.Sprintf("organizations/%s/workspaces/%s/projects/%s/files/%s", tc.OrganizationID, ws, t.ProjectID, rel)
	rc, err := t.Storage.Get(ctx, key)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	body, err := io.ReadAll(io.LimitReader(rc, 64*1024))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// --- Built-in Tool 3: http.get (with SSRF guard) ---

type HTTPGetTool struct {
	Client *http.Client
}

func (t HTTPGetTool) Spec() domrt.ToolSpec {
	return domrt.ToolSpec{
		Name:               "http.get",
		Description:        "Perform a read-only HTTP GET request against a public URL (blocks private/loopback networks).",
		RequiredFields:     []string{"url"},
		RequiredPermission: "http.get",
		Timeout:            15 * time.Second,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url": map[string]any{"type": "string"},
			},
			"required": []string{"url"},
		},
	}
}

func (t HTTPGetTool) Execute(ctx context.Context, _ tenancy.TenantContext, args map[string]any) (string, error) {
	rawURL, _ := args["url"].(string)
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return "", fmt.Errorf("http.get: invalid http/https URL")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(ips) == 0 {
		return "", fmt.Errorf("http.get: failed to resolve host")
	}
	for _, ipAddr := range ips {
		ip := ipAddr.IP
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return "", fmt.Errorf("http.get: access to non-public address %s blocked", ip.String())
		}
	}

	client := t.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

// --- Built-in Tool 4: artifact.markdown.create ---

type MarkdownArtifactCreateTool struct {
	WorkspaceID  string
	ProjectID    string
	MissionRunID string
	ExecutionID  string
	MissionTitle string
	Storage      domrt.ArtifactStorage
	Artifacts    mission.ArtifactRepository
}

func (t MarkdownArtifactCreateTool) Spec() domrt.ToolSpec {
	return domrt.ToolSpec{
		Name:               "artifact.markdown.create",
		Description:        "Create a traceable, SHA-256 verified Markdown Artifact in the active project.",
		RequiredFields:     []string{"name", "content"},
		RequiredPermission: "artifact.markdown.create",
		Timeout:            15 * time.Second,
		HasSideEffect:      true,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":    map[string]any{"type": "string", "description": "Suggested filename; the server derives the final name from the mission topic and timestamp"},
				"content": map[string]any{"type": "string", "description": "Markdown body"},
			},
			"required": []string{"name", "content"},
		},
	}
}

func (t MarkdownArtifactCreateTool) Execute(ctx context.Context, tc tenancy.TenantContext, args map[string]any) (string, error) {
	name, _ := args["name"].(string)
	content, _ := args["content"].(string)
	lowerName := strings.ToLower(path.Base(strings.TrimSpace(name)))
	kind, mime := "markdown", "text/markdown"
	if strings.HasSuffix(lowerName, ".patch") || strings.HasSuffix(lowerName, ".diff") {
		kind, mime = "code_patch", "text/x-diff"
	}
	safeName := DeriveArtifactName(name, t.MissionTitle, time.Now())

	artID := shared.NewID(shared.PrefixArtifact)
	wsID := t.WorkspaceID
	if wsID == "" {
		wsID = "default"
	}
	storageKey := fmt.Sprintf("organizations/%s/workspaces/%s/projects/%s/artifacts/%s/%s",
		tc.OrganizationID, wsID, t.ProjectID, artID, safeName)

	shaHex, sizeBytes, err := t.Storage.Put(ctx, storageKey, strings.NewReader(content))
	if err != nil {
		return "", err
	}

	art := mission.Artifact{
		ID:             artID,
		OrganizationID: tc.OrganizationID,
		ProjectID:      t.ProjectID,
		MissionRunID:   t.MissionRunID,
		ExecutionID:    t.ExecutionID,
		Name:           safeName,
		ArtifactType:   kind,
		MIMEType:       mime,
		StoragePath:    storageKey,
		ContentSHA256:  shaHex,
		SizeBytes:      sizeBytes,
		Version:        1,
		Visibility:     "organization",
		CreatedAt:      time.Now().UTC(),
	}
	if err := t.Artifacts.Create(ctx, tc, art); err != nil {
		return "", err
	}

	b, _ := json.Marshal(map[string]any{
		"artifact_id":    art.ID,
		"name":           art.Name,
		"content_sha256": art.ContentSHA256,
		"size_bytes":     art.SizeBytes,
	})
	return string(b), nil
}

// DeriveArtifactName implements the canonical artifact naming rule:
//
//	report-{YYYYmmdd_HHiiss}-<主题段名>.md   (markdown)
//	patch-{YYYYmmdd_HHiiss}-<主题段名>.patch (code patches, .diff preserved)
//
// The timestamp is server-local; the topic segment is the first clause of the
// mission title (split on common CJK/Latin punctuation), sanitized for
// filesystem use. The model-provided name only decides kind/extension.
func DeriveArtifactName(origName, missionTitle string, now time.Time) string {
	ext := ".md"
	lower := strings.ToLower(path.Base(strings.TrimSpace(origName)))
	if strings.HasSuffix(lower, ".patch") || strings.HasSuffix(lower, ".diff") {
		ext = path.Ext(lower)
	}
	prefix := "report"
	if ext != ".md" {
		prefix = "patch"
	}
	return fmt.Sprintf("%s-%s-%s%s", prefix, now.Format("20060102_150405"), TopicSegment(missionTitle), ext)
}

// TopicSegment extracts a short, filename-safe segment of the mission title.
func TopicSegment(title string) string {
	seg := strings.TrimSpace(title)
	if i := strings.IndexAny(seg, "：:，,、;；/|（(【["); i >= 0 {
		seg = seg[:i]
	}
	seg = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`+"`", r) {
			return -1
		}
		return r
	}, seg)
	seg = strings.TrimSpace(seg)
	if runes := []rune(seg); len(runes) > 16 {
		seg = string(runes[:16])
	}
	if seg == "" {
		seg = "报告"
	}
	return seg
}
