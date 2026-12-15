package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"mosaic/tests"
)

func TestV12ControlledVersionEditingAndIsolation(t *testing.T) {
	clientA := tests.New(t)
	userA := registerUser(t, clientA, "OwnerA", "ownera@mosaic.dev", "password123")

	// 1. Agent: create & append v2 (Append-Only)
	agtCreate := clientA.PostJSON("/api/v1/agents", map[string]any{
		"name":         "Custom Analyst",
		"description":  "v1 analyst",
		"instructions": "Analyze concisely.",
		"model_name":   "mock-default",
		"policies":     map[string]any{"allowed_tools": []string{"project.doc.search"}},
	}).AssertStatus(http.StatusCreated)
	var agtOut struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
		Version struct {
			ID            string `json:"id"`
			VersionNumber int    `json:"version_number"`
			PayloadHash   string `json:"payload_hash"`
		} `json:"version"`
	}
	_ = json.Unmarshal(decodeEnv(t, agtCreate.Body).Data, &agtOut)
	if agtOut.Version.VersionNumber != 1 {
		t.Fatalf("expected agent v1, got %d", agtOut.Version.VersionNumber)
	}

	agtUpdate := clientA.PutJSON("/api/v1/agents/"+agtOut.Agent.ID, map[string]any{
		"name":         "Custom Analyst v2",
		"instructions": "Analyze with citations.",
		"model_name":   "mock-v2",
		"policies":     map[string]any{"allowed_tools": []string{"project.doc.search", "project.file.read"}},
	}).AssertOK()
	var agtV2 struct {
		Version struct {
			ID            string `json:"id"`
			VersionNumber int    `json:"version_number"`
			PayloadHash   string `json:"payload_hash"`
		} `json:"version"`
	}
	_ = json.Unmarshal(decodeEnv(t, agtUpdate.Body).Data, &agtV2)
	if agtV2.Version.VersionNumber != 2 || agtV2.Version.ID == agtOut.Version.ID || agtV2.Version.PayloadHash == agtOut.Version.PayloadHash {
		t.Fatalf("expected immutable agent v2, got %+v", agtV2.Version)
	}

	// 2. Team: create & append v2 (Append-Only)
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
			ID string `json:"id"`
		} `json:"team"`
		Version struct {
			ID            string `json:"id"`
			VersionNumber int    `json:"version_number"`
		} `json:"version"`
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
		Version struct {
			ID            string `json:"id"`
			VersionNumber int    `json:"version_number"`
		} `json:"version"`
	}
	_ = json.Unmarshal(decodeEnv(t, tmUpdate.Body).Data, &tmV2)
	if tmV2.Version.VersionNumber != 2 || tmV2.Version.ID == tmOut.Version.ID {
		t.Fatalf("expected team v2, got %+v", tmV2.Version)
	}

	// Negative: empty members rejected
	clientA.PutJSON("/api/v1/teams/"+tmOut.Team.ID, map[string]any{
		"name":    "Invalid Team",
		"members": []map[string]any{},
	}).AssertStatus(http.StatusBadRequest)

	// 3. WorkflowTemplate: create & append v2 (Append-Only)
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
			ID string `json:"id"`
		} `json:"template"`
		Version struct {
			ID            string `json:"id"`
			VersionNumber int    `json:"version_number"`
		} `json:"version"`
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
		Version struct {
			ID            string `json:"id"`
			VersionNumber int    `json:"version_number"`
		} `json:"version"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfUpdate.Body).Data, &wfV2)
	if wfV2.Version.VersionNumber != 2 || wfV2.Version.ID == wfOut.Version.ID {
		t.Fatalf("expected workflow v2, got %+v", wfV2.Version)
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

	// 5. Negative: Viewer role cannot update versions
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
