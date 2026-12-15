package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"

	"mosaic/tests"
)

func TestV16ContextRefFreezesAndInjects(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "CtxOwner", "ctx-owner@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	projectID := user.Bootstrap.DefaultProjectID

	docRes := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": projectID,
		"title":      "架构备忘",
		"content":    "编排器按就绪调度，不按阶段名。",
	}).AssertStatus(http.StatusCreated)
	var doc struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, docRes.Body).Data, &doc); err != nil {
		t.Fatalf("decode doc: %v", err)
	}

	wfID := createResearchWorkflow(t, scoped, user.Bootstrap.DefaultAgentID)
	sub := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           projectID,
		"workflow_template_id": wfID,
		"goal":                 "根据备忘继续",
		"execute_now":          true,
		"entry_source":         "wizard",
		"context_refs": []map[string]string{{
			"source_type": "document",
			"source_id":   doc.ID,
		}},
	}).AssertStatus(http.StatusAccepted)
	var submitted struct {
		Mission struct {
			ID string `json:"id"`
		} `json:"mission"`
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, sub.Body).Data, &submitted); err != nil {
		t.Fatalf("decode submit: %v body=%s", err, sub.Body)
	}

	body := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK().Body
	if !strings.Contains(body, "编排器按就绪调度") {
		t.Fatalf("frozen document text must reach the prompt: %s", body)
	}
	if !strings.Contains(body, `"manifest_hash":"`) || strings.Contains(body, `"manifest_hash":""`) {
		t.Fatalf("manifest hash must be set: %s", body)
	}
	again := scoped.GetJSON("/api/v1/mission-runs/" + submitted.MissionRun.ID).AssertOK().Body
	if manifestHash(t, body) != manifestHash(t, again) {
		t.Fatal("manifest hash changed across reads")
	}

	scoped.PostJSON("/api/v1/missions/"+submitted.Mission.ID+"/context-refs", map[string]string{
		"source_type": "document",
		"source_id":   doc.ID,
	}).AssertStatus(http.StatusBadRequest)
}

func TestV16DerivedFromAndCrossProjectRef(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "CtxDerive", "ctx-derive@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	projectID := user.Bootstrap.DefaultProjectID
	wfID := createResearchWorkflow(t, scoped, user.Bootstrap.DefaultAgentID)

	parent := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           projectID,
		"workflow_template_id": wfID,
		"goal":                 "先做分析",
		"execute_now":          false,
	}).AssertStatus(http.StatusCreated)
	var parentBody struct {
		Mission struct {
			ID string `json:"id"`
		} `json:"mission"`
	}
	if err := json.Unmarshal(decodeEnv(t, parent.Body).Data, &parentBody); err != nil {
		t.Fatalf("decode parent: %v body=%s", err, parent.Body)
	}

	child := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":              projectID,
		"workflow_template_id":    wfID,
		"goal":                    "接着改",
		"execute_now":             false,
		"derived_from_mission_id": parentBody.Mission.ID,
	}).AssertStatus(http.StatusCreated)
	var childBody struct {
		Mission struct {
			ID string `json:"id"`
		} `json:"mission"`
	}
	if err := json.Unmarshal(decodeEnv(t, child.Body).Data, &childBody); err != nil {
		t.Fatalf("decode child: %v", err)
	}
	ctx := scoped.GetJSON("/api/v1/missions/" + childBody.Mission.ID + "/context").AssertOK().Body
	if !strings.Contains(ctx, parentBody.Mission.ID) || !strings.Contains(ctx, "先做分析") {
		t.Fatalf("derived_from missing: %s", ctx)
	}
	scoped.DeleteJSON("/api/v1/missions/" + childBody.Mission.ID + "/derived-from").AssertOK()
	cleared := scoped.GetJSON("/api/v1/missions/" + childBody.Mission.ID + "/context").AssertOK().Body
	if strings.Contains(cleared, parentBody.Mission.ID) {
		t.Fatalf("derived_from still present: %s", cleared)
	}

	other := scoped.PostJSON("/api/v1/projects", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"name":         "另一个项目",
		"kind":         "research",
	}).AssertStatus(http.StatusCreated)
	var otherProj struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, other.Body).Data, &otherProj); err != nil {
		t.Fatalf("decode project: %v", err)
	}
	foreignDoc := scoped.PostJSON("/api/v1/documents", map[string]string{
		"project_id": otherProj.ID,
		"title":      "别人的资料",
		"content":    "不应被引用",
	}).AssertStatus(http.StatusCreated)
	var foreign struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(decodeEnv(t, foreignDoc.Body).Data, &foreign); err != nil {
		t.Fatalf("decode foreign doc: %v", err)
	}
	scoped.PostJSON("/api/v1/missions/"+childBody.Mission.ID+"/context-refs", map[string]string{
		"source_type": "document",
		"source_id":   foreign.ID,
	}).AssertStatus(http.StatusNotFound)
}

func createResearchWorkflow(t *testing.T, scoped *laraveltest.Client, agentID string) string {
	t.Helper()
	created := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "上下文验证流",
		"description": "one research stage",
		"stages": []map[string]any{
			{"name": "调研", "required": true, "stage_role": "research", "agent_id": agentID},
		},
	}).AssertStatus(http.StatusCreated)
	var wf struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &wf); err != nil {
		t.Fatalf("decode workflow: %v", err)
	}
	return wf.Template.ID
}

func manifestHash(t *testing.T, body string) string {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &env); err != nil {
		t.Fatal(err)
	}
	var detail struct {
		Context struct {
			ManifestHash string `json:"manifest_hash"`
		} `json:"context"`
	}
	if err := json.Unmarshal(env.Data, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Context.ManifestHash == "" {
		t.Fatalf("empty manifest hash in %s", body)
	}
	return detail.Context.ManifestHash
}
