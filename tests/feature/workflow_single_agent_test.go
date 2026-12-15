package feature_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"mosaic/tests"
)

func TestWorkflowStagesRequireSingleExistingAgent(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "WfAgent", "wf-agent@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	agentID := user.Bootstrap.DefaultAgentID

	// 1. Non-approval stage without agent_id is rejected at creation.
	bad := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name": "missing-agent",
		"stages": []map[string]any{
			{"name": "planning", "required": true},
		},
	}).AssertStatus(http.StatusBadRequest)
	if env := decodeEnv(t, bad.Body); env.Code != 20001 {
		t.Fatalf("expected invalid param, got %+v", env)
	}

	// 2. Non-existent agent_id is rejected.
	missing := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name": "unknown-agent",
		"stages": []map[string]any{
			{"name": "planning", "required": true, "agent_id": "agt_missing"},
		},
	}).AssertStatus(http.StatusBadRequest)
	if env := decodeEnv(t, missing.Body); env.Code != 20001 {
		t.Fatalf("expected invalid param for unknown agent, got %+v", env)
	}

	// 3. Non-approval stage with explicit agent + approval gate without agent is accepted.
	created := scoped.PostJSON("/api/v1/workflows", map[string]any{
		"name": "pinned-agent-flow",
		"stages": []map[string]any{
			{"name": "planning", "required": true, "stage_role": "planning", "agent_id": agentID},
			{"name": "human_approval", "required": true, "requires_approval": true, "stage_role": "review"},
		},
	}).AssertStatus(http.StatusCreated)
	var wf struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
		Version struct {
			StagesJSON string `json:"stages_json"`
		} `json:"version"`
	}
	if err := json.Unmarshal(decodeEnv(t, created.Body).Data, &wf); err != nil {
		t.Fatalf("decode workflow: %v", err)
	}
	var stages []map[string]any
	if err := json.Unmarshal([]byte(wf.Version.StagesJSON), &stages); err != nil {
		t.Fatalf("decode stages: %v", err)
	}
	if stages[0]["agent_id"] != agentID {
		t.Fatalf("planning stage agent_id = %v, want %s", stages[0]["agent_id"], agentID)
	}
	if _, ok := stages[1]["agent_id"]; ok {
		t.Fatalf("approval stage must not carry agent_id: %s", wf.Version.StagesJSON)
	}
}

func TestPresetWorkflowStagesPinAgentIDs(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "PresetAgent", "preset-agent@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)
	scoped.PostJSON("/api/v1/research/team-missions", map[string]string{"topic": "preset pin check"}).
		AssertStatus(http.StatusAccepted)

	wfs := scoped.GetJSON("/api/v1/workflows").AssertOK()
	var list struct {
		Items []struct {
			ID      string `json:"id"`
			SeedKey string `json:"seed_key"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, wfs.Body).Data, &list); err != nil {
		t.Fatalf("decode workflows: %v", err)
	}
	var presetID string
	for _, w := range list.Items {
		if w.SeedKey == "preset:research:workflow" {
			presetID = w.ID
		}
	}
	if presetID == "" {
		t.Fatalf("preset research workflow not found: %s", wfs.Body)
	}
	vers := scoped.GetJSON("/api/v1/workflows/" + presetID + "/versions").AssertOK()
	var verList struct {
		Items []struct {
			StagesJSON string `json:"stages_json"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, vers.Body).Data, &verList); err != nil || len(verList.Items) == 0 {
		t.Fatalf("decode workflow versions: %v %s", err, vers.Body)
	}
	latest := verList.Items[len(verList.Items)-1].StagesJSON
	var stages []struct {
		Name             string `json:"name"`
		ExecutorKind     string `json:"executor_kind"`
		TeamID           string `json:"team_id"`
		AgentID          string `json:"agent_id"`
		RequiresApproval bool   `json:"requires_approval"`
	}
	if err := json.Unmarshal([]byte(latest), &stages); err != nil {
		t.Fatalf("decode preset stages: %v", err)
	}
	if len(stages) != 2 || stages[0].ExecutorKind != "team" || stages[0].TeamID == "" {
		t.Fatalf("preset workflow must be one team node, got %s", latest)
	}
	if !stages[1].RequiresApproval || stages[1].AgentID != "" || stages[1].TeamID != "" {
		t.Fatalf("approval stage must not bind an executor: %s", latest)
	}
}
