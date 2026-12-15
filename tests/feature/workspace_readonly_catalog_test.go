package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"mosaic/tests"
)

func TestWorkspaceCatalogVersionsAndRunSnapshot(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "CatalogUser", "catalog@mosaic.dev", "password123")

	agentsRes := client.GetJSON("/api/v1/agents").AssertOK()
	var agents struct {
		Items []struct {
			ID               string `json:"id"`
			CurrentVersionID string `json:"current_version_id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, agentsRes.Body).Data, &agents)
	if len(agents.Items) != 1 {
		t.Fatalf("expected the default agent, got %+v", agents.Items)
	}
	verRes := client.GetJSON("/api/v1/agents/" + agents.Items[0].ID + "/versions").AssertOK()
	if !strings.Contains(verRes.Body, "instructions") || !strings.Contains(verRes.Body, "allowed_tools") {
		t.Fatalf("agent version missing instructions or tools: %s", verRes.Body)
	}

	wfRes := client.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "Catalog Stages",
		"description": "read only",
		"stages": []map[string]any{
			{"name": "planning", "required": true, "agent_id": agents.Items[0].ID},
			{"name": "human_approval", "required": true, "requires_approval": true},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wfOut)
	stages := client.GetJSON("/api/v1/workflows/" + wfOut.Template.ID + "/versions").AssertOK()
	if !strings.Contains(stages.Body, "planning") || !strings.Contains(stages.Body, "human_approval") {
		t.Fatalf("workflow stages missing: %s", stages.Body)
	}

	tmRes := client.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"name":         "Catalog Team",
		"description":  "read only",
		"members": []map[string]any{{
			"agent_id":         agents.Items[0].ID,
			"agent_version_id": agents.Items[0].CurrentVersionID,
			"responsibility":   "planning",
			"enabled":          true,
		}},
	}).AssertStatus(http.StatusCreated)
	var tmOut struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, tmRes.Body).Data, &tmOut)
	members := client.GetJSON("/api/v1/teams/" + tmOut.Team.ID + "/versions").AssertOK()
	if !strings.Contains(members.Body, "planning") || !strings.Contains(members.Body, agents.Items[0].ID) {
		t.Fatalf("team members missing: %s", members.Body)
	}

	ask := client.PostJSON("/api/v1/quick-ask", map[string]string{"prompt": "snapshot check"}).AssertStatus(http.StatusAccepted)
	var askOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, ask.Body).Data, &askOut)
	detail := client.GetJSON("/api/v1/mission-runs/" + askOut.MissionRun.ID).AssertOK()
	if !strings.Contains(detail.Body, `"config_snapshot_hash":"`) {
		t.Fatalf("run detail missing plan snapshot hash: %s", detail.Body)
	}
}
