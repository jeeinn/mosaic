package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

func TestV12ControlledVersionEditingAndIsolation(t *testing.T) {
	clientA := tests.New(t)
	userA := registerUser(t, clientA, "OwnerA", "ownera@mosaic.dev", "password123")

	// 1. Agent: create then update in place (live configuration, no version rows)
	agtCreate := clientA.PostJSON("/api/v1/agents", map[string]any{
		"name":         "Custom Analyst",
		"description":  "v1 analyst",
		"instructions": "Analyze concisely.",
		"model_name":   "mock-default",
		"policies":     map[string]any{"allowed_tools": []string{"project.doc.search"}},
	}).AssertStatus(http.StatusCreated)
	var agtOut struct {
		Agent struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Instructions string `json:"instructions"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, agtCreate.Body).Data, &agtOut)
	if agtOut.Agent.ID == "" || agtOut.Agent.Instructions != "Analyze concisely." {
		t.Fatalf("unexpected agent create payload: %+v", agtOut.Agent)
	}

	agtUpdate := clientA.PutJSON("/api/v1/agents/"+agtOut.Agent.ID, map[string]any{
		"name":         "Custom Analyst v2",
		"instructions": "Analyze with citations.",
		"model_name":   "mock-v2",
		"policies":     map[string]any{"allowed_tools": []string{"project.doc.search", "project.file.read"}},
	}).AssertOK()
	var agtV2 struct {
		Agent struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Instructions string `json:"instructions"`
			ModelName    string `json:"model_name"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(decodeEnv(t, agtUpdate.Body).Data, &agtV2)
	if agtV2.Agent.ID != agtOut.Agent.ID || agtV2.Agent.Instructions != "Analyze with citations." || agtV2.Agent.ModelName != "mock-v2" {
		t.Fatalf("expected in-place agent update, got %+v", agtV2.Agent)
	}

	// 2. Team: create then update in place
	tmCreate := clientA.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": userA.Bootstrap.DefaultWorkspaceID,
		"name":         "Editable Team",
		"description":  "v1 team",
		"members": []map[string]any{{
			"agent_id":       agtOut.Agent.ID,
			"responsibility": "analyst",
			"enabled":        true,
		}},
	}).AssertStatus(http.StatusCreated)
	var tmOut struct {
		Team struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, tmCreate.Body).Data, &tmOut)

	tmUpdate := clientA.PutJSON("/api/v1/teams/"+tmOut.Team.ID, map[string]any{
		"name":        "Editable Team v2",
		"description": "updated roles",
		"members": []map[string]any{{
			"agent_id":       agtOut.Agent.ID,
			"responsibility": "reviewer",
			"enabled":        true,
		}},
	}).AssertOK()
	var tmV2 struct {
		Team struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			MembersJSON string `json:"members_json"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, tmUpdate.Body).Data, &tmV2)
	if tmV2.Team.ID != tmOut.Team.ID || tmV2.Team.Name != "Editable Team v2" || !strings.Contains(tmV2.Team.MembersJSON, "reviewer") {
		t.Fatalf("expected in-place team update, got %+v", tmV2.Team)
	}

	// Negative: empty members rejected
	clientA.PutJSON("/api/v1/teams/"+tmOut.Team.ID, map[string]any{
		"name":    "Invalid Team",
		"members": []map[string]any{},
	}).AssertStatus(http.StatusBadRequest)

	// 3. WorkflowTemplate: create then update in place
	wfCreate := clientA.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "Editable Workflow",
		"description": "v1 stages",
		"stages": []map[string]any{
			{"name": "planning", "required": true, "agent_id": agtOut.Agent.ID},
			{"name": "execution", "required": true, "agent_id": agtOut.Agent.ID},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfCreate.Body).Data, &wfOut)

	wfUpdate := clientA.PutJSON("/api/v1/workflows/"+wfOut.Template.ID, map[string]any{
		"name":        "Editable Workflow v2",
		"description": "with approval",
		"stages": []map[string]any{
			{"name": "planning", "required": true, "agent_id": agtOut.Agent.ID},
			{"name": "execution", "required": true, "agent_id": agtOut.Agent.ID},
			{"name": "human_approval", "required": true, "requires_approval": true},
		},
	}).AssertOK()
	var wfV2 struct {
		Template struct {
			ID         string `json:"id"`
			Name       string `json:"name"`
			StagesJSON string `json:"stages_json"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfUpdate.Body).Data, &wfV2)
	if wfV2.Template.ID != wfOut.Template.ID || wfV2.Template.Name != "Editable Workflow v2" || !strings.Contains(wfV2.Template.StagesJSON, "human_approval") {
		t.Fatalf("expected in-place workflow update, got %+v", wfV2.Template)
	}

	// Negative: empty stage name rejected
	clientA.PutJSON("/api/v1/workflows/"+wfOut.Template.ID, map[string]any{
		"name":   "Invalid Workflow",
		"stages": []map[string]any{{"name": "   ", "required": true}},
	}).AssertStatus(http.StatusBadRequest)

	// 4. Negative: cross-tenant update & cross-tenant agent reference rejected (same DB, different tenant)
	clientA.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	userB := registerUser(t, clientA, "OwnerB", "ownerb@mosaic.dev", "password123")

	clientA.PutJSON("/api/v1/teams/"+tmOut.Team.ID, map[string]any{
		"name": "Hijack Team",
		"members": []map[string]any{{
			"agent_id":       agtOut.Agent.ID,
			"responsibility": "planning",
			"enabled":        true,
		}},
	}).AssertStatus(http.StatusNotFound)

	clientA.PutJSON("/api/v1/workflows/"+wfOut.Template.ID, map[string]any{
		"name":   "Hijack Workflow",
		"stages": []map[string]any{{"name": "planning", "required": true}},
	}).AssertStatus(http.StatusNotFound)

	clientA.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": userB.Bootstrap.DefaultWorkspaceID,
		"name":         "Cross Tenant Ref",
		"members": []map[string]any{{
			"agent_id":       agtOut.Agent.ID,
			"responsibility": "planning",
			"enabled":        true,
		}},
	}).AssertStatus(http.StatusNotFound)

	// 5. Negative: Viewer role cannot edit live configuration
	clientA.PostJSON("/api/v1/auth/logout", nil).AssertOK()
	_ = registerUser(t, clientA, "ViewerA", "viewera@mosaic.dev", "password123")
	clientA.PostJSON("/api/v1/auth/logout", nil).AssertOK()

	clientA.PostJSON("/api/v1/auth/login", map[string]string{"email": "ownera@mosaic.dev", "password": "password123"}).AssertOK()
	clientA.PostJSON("/api/v1/members", map[string]string{
		"email": "viewera@mosaic.dev",
		"role":  "viewer",
	}).AssertStatus(http.StatusCreated)
	clientA.PostJSON("/api/v1/auth/logout", nil).AssertOK()

	clientA.PostJSON("/api/v1/auth/login", map[string]string{"email": "viewera@mosaic.dev", "password": "password123"}).AssertOK()
	viewerScoped := clientA.WithHeader("X-Organization-ID", userA.Bootstrap.DefaultOrganizationID)
	viewerScoped.PutJSON("/api/v1/teams/"+tmOut.Team.ID, map[string]any{
		"name": "Viewer Edit",
		"members": []map[string]any{{
			"agent_id":       agtOut.Agent.ID,
			"responsibility": "planning",
			"enabled":        true,
		}},
	}).AssertStatus(http.StatusForbidden)
	viewerScoped.PutJSON("/api/v1/workflows/"+wfOut.Template.ID, map[string]any{
		"name":   "Viewer Edit WF",
		"stages": []map[string]any{{"name": "planning", "required": true}},
	}).AssertStatus(http.StatusForbidden)
}
