package feature_test

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"mosaic/tests"
)

func TestV13DevelopmentSandboxTestRun(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal("git is required for the read-only clone")
	}
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	client := tests.New(t)
	user := registerUser(t, client, "SandboxDev", "sandbox-dev@mosaic.dev", "password123")

	repo := initLocalGitRepo(t)
	devProj := createDevelopmentProject(t, client, user.Bootstrap.DefaultWorkspaceID)
	client.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  repo,
	}).AssertStatus(http.StatusCreated)
	subRes := client.PostJSON("/api/v1/development/team-missions", map[string]string{
		"topic":      "run sandbox tests after patch",
		"project_id": devProj,
	}).AssertStatus(http.StatusAccepted)
	var subOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subOut)

	detail := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var paused struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		Executions []struct {
			ToolCallsJSON string `json:"tool_calls_json"`
		} `json:"executions"`
		Approvals []struct {
			ID string `json:"id"`
		} `json:"approvals"`
	}
	_ = json.Unmarshal(decodeEnv(t, detail.Body).Data, &paused)
	if paused.MissionRun.Status != "waiting_approval" {
		t.Fatalf("expected waiting_approval, got %s body=%s", paused.MissionRun.Status, detail.Body)
	}

	foundSandbox := false
	for _, ex := range paused.Executions {
		var calls []map[string]any
		if err := json.Unmarshal([]byte(ex.ToolCallsJSON), &calls); err != nil {
			// PG jsonb / compact SQLite may wrap differently; fall back to raw scan of unmarshaled object.
			var one map[string]any
			if err2 := json.Unmarshal([]byte(ex.ToolCallsJSON), &one); err2 == nil {
				calls = []map[string]any{one}
			} else {
				continue
			}
		}
		for _, c := range calls {
			name, _ := c["tool_name"].(string)
			if name == "" {
				name, _ = c["name"].(string)
			}
			if name == "sandbox.test.run" {
				foundSandbox = true
				break
			}
		}
		if foundSandbox {
			break
		}
	}
	if !foundSandbox {
		t.Fatalf("expected sandbox.test.run in execution tool calls, body=%s", detail.Body)
	}

	// Tester agent version must allow sandbox.test.run
	agents := client.GetJSON("/api/v1/agents").AssertOK()
	if !strings.Contains(agents.Body, "Development Tester") {
		t.Fatalf("expected Development Tester agent: %s", agents.Body)
	}
	var agentList struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, agents.Body).Data, &agentList)
	testerID := ""
	for _, a := range agentList.Items {
		if a.Name == "Development Tester" {
			testerID = a.ID
			break
		}
	}
	if testerID == "" {
		t.Fatal("Development Tester agent missing")
	}
	vers := client.GetJSON("/api/v1/agents/" + testerID + "/versions").AssertOK()
	if !strings.Contains(vers.Body, "sandbox.test.run") {
		t.Fatalf("Tester allowed_tools missing sandbox.test.run: %s", vers.Body)
	}
}
