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
			ID           string `json:"id"`
			Name         string `json:"name"`
			Instructions string `json:"instructions"`
			PoliciesJSON string `json:"policies_json"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, agentsRes.Body).Data, &agents)
	// Registration also seeds the built-in development preset agents; pick the default research one.
	var defaultAgentIdx = -1
	for i, a := range agents.Items {
		if a.Name == "默认调研智能体" {
			defaultAgentIdx = i
			break
		}
	}
	if defaultAgentIdx < 0 {
		t.Fatalf("expected the default research agent, got %+v", agents.Items)
	}
	defaultAgent := agents.Items[defaultAgentIdx]
	if defaultAgent.Instructions == "" || !strings.Contains(defaultAgent.PoliciesJSON, "allowed_tools") {
		t.Fatalf("live agent missing instructions or tools: %+v", defaultAgent)
	}

	wfRes := client.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "Catalog Stages",
		"description": "read only",
		"stages": []map[string]any{
			{"name": "planning", "required": true, "agent_id": defaultAgent.ID},
			{"name": "human_approval", "required": true, "requires_approval": true},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID         string `json:"id"`
			StagesJSON string `json:"stages_json"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wfOut)
	if !strings.Contains(wfOut.Template.StagesJSON, "planning") || !strings.Contains(wfOut.Template.StagesJSON, "human_approval") {
		t.Fatalf("workflow stages missing: %+v", wfOut.Template)
	}

	tmRes := client.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"name":         "Catalog Team",
		"description":  "read only",
		"members": []map[string]any{{
			"agent_id":       defaultAgent.ID,
			"responsibility": "planning",
			"enabled":        true,
		}},
	}).AssertStatus(http.StatusCreated)
	var tmOut struct {
		Team struct {
			ID          string `json:"id"`
			MembersJSON string `json:"members_json"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, tmRes.Body).Data, &tmOut)
	if !strings.Contains(tmOut.Team.MembersJSON, "planning") || !strings.Contains(tmOut.Team.MembersJSON, defaultAgent.ID) {
		t.Fatalf("team members missing: %+v", tmOut.Team)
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
