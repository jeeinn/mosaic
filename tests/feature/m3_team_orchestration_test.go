package feature_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	inertiaadapter "mosaic/adapters/inertia"
	"mosaic/adapters/orm"
	"mosaic/domain/mission"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	"mosaic/tests"
)

func TestM3MultiAgentTeamCollaborationDAGAndCAS(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	user := registerUser(t, client, "TeamLead", "m3@mosaic.dev", "password123")

	createAgent := func(name, instructions string, allowedTools []string) string {
		res := client.PostJSON("/api/v1/agents", map[string]any{
			"name":         name,
			"instructions": instructions,
			"model_name":   "mock-mosaic-1",
			"capabilities": []string{strings.ToLower(name)},
			"policies": map[string]any{
				"allowed_tools":    allowedTools,
				"max_iterations":   5,
				"max_tokens":       12000,
				"max_duration_sec": 30,
				"max_tool_calls":   6,
			},
		}).AssertStatus(http.StatusCreated)
		var out struct {
			Agent struct {
				ID string `json:"id"`
			} `json:"agent"`
		}
		_ = json.Unmarshal(decodeEnv(t, res.Body).Data, &out)
		return out.Agent.ID
	}

	// 1. Create 3 distinct specialized Agents (AC-05)
	researcherID := createAgent("Researcher", "Collect facts about the target topic.", []string{"project.read"})
	analystID := createAgent("Analyst", "Compare architectures and trade-offs.", []string{"project.read"})
	writerID := createAgent("Writer", "Synthesize findings and save Markdown report.", []string{"project.read", "artifact.markdown.create"})

	// 2. Create Team with 3 Agents
	teamRes := client.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"name":         "Multi-Agent Research Squad",
		"description":  "3-agent research team",
		"members": []map[string]any{
			{"agent_id": researcherID, "responsibility": "research", "enabled": true},
			{"agent_id": analystID, "responsibility": "analysis", "enabled": true},
			{"agent_id": writerID, "responsibility": "report", "enabled": true},
		},
	}).AssertStatus(http.StatusCreated)
	var teamData struct {
		Team struct {
			ID               string `json:"id"`
			CurrentVersionID string `json:"current_version_id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, teamRes.Body).Data, &teamData)

	// 3. Create WorkflowTemplate (research -> analysis -> report)
	wfRes := client.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "Research 3-Stage Pipeline",
		"description": "Research -> Analysis -> Report",
		"stages": []map[string]any{
			{"name": "research", "required": true, "agent_id": researcherID},
			{"name": "analysis", "required": true, "agent_id": analystID},
			{"name": "report", "required": true, "agent_id": writerID},
		},
	}).AssertStatus(http.StatusCreated)
	var wfData struct {
		Template struct {
			ID               string `json:"id"`
			CurrentVersionID string `json:"current_version_id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wfData)

	// 4. AC-04 Negative test: cyclic candidate plan MUST be rejected with 422 / CodeDAGInvalid (20012)
	badRes := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"team_id":              teamData.Team.ID,
		"workflow_template_id": wfData.Template.ID,
		"goal":                 "Cyclic plan test",
		"candidate_plan": map[string]any{
			"nodes": []map[string]any{
				{"key": "a", "title": "A", "stage": "research", "agent_id": researcherID, "depends_on": []string{"c"}},
				{"key": "b", "title": "B", "stage": "analysis", "agent_id": analystID, "depends_on": []string{"a"}},
				{"key": "c", "title": "C", "stage": "report", "agent_id": writerID, "depends_on": []string{"b"}},
			},
		},
	}).AssertStatus(http.StatusUnprocessableEntity)
	badEnv := decodeEnv(t, badRes.Body)
	if badEnv.Code != inertiaadapter.CodeDAGInvalid {
		t.Fatalf("expected CodeDAGInvalid (%d), got %d (%s)", inertiaadapter.CodeDAGInvalid, badEnv.Code, badRes.Body)
	}

	// 5. AC-05 Positive test: submit 3-Agent Team Mission via Durable Workflow
	subRes := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"team_id":              teamData.Team.ID,
		"workflow_template_id": wfData.Template.ID,
		"goal":                 "Evaluate Go full-stack frameworks for AI platforms",
	}).AssertStatus(http.StatusAccepted)
	var subData struct {
		Mission struct {
			ID     string  `json:"id"`
			TeamID *string `json:"team_id"`
		} `json:"mission"`
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
		WorkflowID string `json:"workflow_id"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subData)
	if subData.Mission.TeamID == nil || *subData.Mission.TeamID != teamData.Team.ID || subData.WorkflowID == "" {
		t.Fatalf("unexpected team mission submit payload: %+v", subData)
	}

	// 6. Verify completed 3-Agent run detail, 4-version snapshot, artifact & SHA-256 evidence chain!
	detailRes := client.GetJSON("/api/v1/mission-runs/" + subData.MissionRun.ID).AssertOK()
	var detail struct {
		Mission struct {
			Status string `json:"status"`
		} `json:"mission"`
		MissionRun struct {
			Status            string `json:"status"`
			TeamVersionID     string `json:"team_version_id"`
			WorkflowVersionID string `json:"workflow_version_id"`
		} `json:"mission_run"`
		Snapshot struct {
			WorkflowVersionID  string `json:"workflow_version_id"`
			TeamVersionID      string `json:"team_version_id"`
			ConfigSnapshotHash string `json:"config_snapshot_hash"`
		} `json:"snapshot"`
		Integrity struct {
			Verified         bool     `json:"verified"`
			CheckedEntries   int      `json:"checked_entries"`
			CheckedArtifacts int      `json:"checked_artifacts"`
			Issues           []string `json:"issues"`
		} `json:"integrity"`
		WorkItems []struct {
			StageName string `json:"stage_name"`
			Status    string `json:"status"`
		} `json:"work_items"`
		Executions []struct {
			Status         string `json:"status"`
			AgentVersionID string `json:"agent_version_id"`
		} `json:"executions"`
		Artifacts []struct {
			Name string `json:"name"`
		} `json:"artifacts"`
	}
	_ = json.Unmarshal(decodeEnv(t, detailRes.Body).Data, &detail)

	if detail.Mission.Status != "completed" || detail.MissionRun.Status != "completed" {
		t.Fatalf("expected completed mission & run, got mission=%s run=%s", detail.Mission.Status, detail.MissionRun.Status)
	}
	if detail.Snapshot.WorkflowVersionID != wfData.Template.CurrentVersionID || detail.Snapshot.TeamVersionID != teamData.Team.CurrentVersionID {
		t.Fatalf("expected 4-version snapshot to freeze team & workflow versions, got: %+v", detail.Snapshot)
	}
	if len(detail.WorkItems) != 3 || len(detail.Executions) != 3 {
		t.Fatalf("expected 3 work items and 3 executions, got wi=%d exe=%d", len(detail.WorkItems), len(detail.Executions))
	}
	distinctAgentVers := map[string]bool{}
	for _, ex := range detail.Executions {
		if ex.Status != "succeeded" {
			t.Fatalf("expected all 3 executions succeeded, got: %+v", detail.Executions)
		}
		distinctAgentVers[ex.AgentVersionID] = true
	}
	if len(distinctAgentVers) != 3 {
		t.Fatalf("AC-05 check failed: expected 3 distinct agent versions collaborating, got %d", len(distinctAgentVers))
	}
	if len(detail.Artifacts) != 1 {
		t.Fatalf("expected 1 artifact from Writer agent, got: %+v", detail.Artifacts)
	}
	assertArtifactNameShape(t, detail.Artifacts[0].Name, "report")
	if !detail.Integrity.Verified || detail.Integrity.CheckedEntries != 5 || detail.Integrity.CheckedArtifacts != 1 {
		t.Fatalf("expected verified 5-node evidence chain (config+3 exe+1 artifact), got: %+v", detail.Integrity)
	}

	// 7. Storage-layer CAS gate negative test: stale status update MUST fail with ErrStateConflict!
	tc := tenancy.TenantContext{OrganizationID: user.Bootstrap.DefaultOrganizationID, UserID: user.User.ID, Role: tenancy.RoleOwner}
	repo := orm.MissionRepository{}
	err := repo.TransitionMissionStatus(ctx, tc, subData.Mission.ID, mission.MissionReady, mission.MissionRunning, time.Now().UTC())
	if !errors.Is(err, shared.ErrStateConflict) {
		t.Fatalf("expected ErrStateConflict on stale CAS status update, got: %v", err)
	}

	// 8. Append-Only trigger on workflow_versions
	if _, err := db.Exec(ctx, "UPDATE workflow_versions SET version_number = 99"); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
		t.Fatalf("expected append_only_violation on UPDATE workflow_versions, got: %v", err)
	}
	if _, err := db.Exec(ctx, "DELETE FROM workflow_versions"); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
		t.Fatalf("expected append_only_violation on DELETE workflow_versions, got: %v", err)
	}
}

// TestSubmitAllowsPinnedAgentOutsideMissionTeam: a stage's agent_id is the executor.
// mission.team_id does not have to cover every pinned agent.
// (not mid plan-and-freeze), matching the frozen-team integrity failure seen in UI.
func TestSubmitAllowsPinnedAgentOutsideMissionTeam(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "TeamMismatch", "team-mismatch@mosaic.dev", "password123")

	mkAgent := func(name string) string {
		res := client.PostJSON("/api/v1/agents", map[string]any{
			"name":         name,
			"instructions": "test",
			"model_name":   "mock-mosaic-1",
			"capabilities": []string{"test"},
			"policies": map[string]any{
				"allowed_tools":    []string{"project.read"},
				"max_iterations":   3,
				"max_tokens":       4000,
				"max_duration_sec": 20,
				"max_tool_calls":   3,
			},
		}).AssertStatus(http.StatusCreated)
		var out struct {
			Agent struct {
				ID string `json:"id"`
			} `json:"agent"`
		}
		_ = json.Unmarshal(decodeEnv(t, res.Body).Data, &out)
		return out.Agent.ID
	}
	inTeam := mkAgent("InTeamDev")
	outside := mkAgent("OutsideDev")

	teamRes := client.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"name":         "Research Only",
		"members": []map[string]any{
			{"agent_id": inTeam, "responsibility": "research", "enabled": true},
		},
	}).AssertStatus(http.StatusCreated)
	var teamData struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, teamRes.Body).Data, &teamData)

	wfRes := client.PostJSON("/api/v1/workflows", map[string]any{
		"name": "Pinned Outside Agent",
		"stages": []map[string]any{
			{"name": "execution", "required": true, "agent_id": outside},
		},
	}).AssertStatus(http.StatusCreated)
	var wfData struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wfData)

	// A pinned agent stage does not have to belong to the mission's team.
	// The stage names its own executor; the team only executes stages that select it.
	withTeam := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"team_id":              teamData.Team.ID,
		"workflow_template_id": wfData.Template.ID,
		"goal":                 "pinned agent stays on the stage",
		"execute_now":          false,
	}).AssertStatus(http.StatusCreated)
	var pinned struct {
		Mission struct {
			TeamID *string `json:"team_id"`
		} `json:"mission"`
	}
	_ = json.Unmarshal(decodeEnv(t, withTeam.Body).Data, &pinned)
	if pinned.Mission.TeamID == nil || *pinned.Mission.TeamID != teamData.Team.ID {
		t.Fatalf("mission should keep the requested team, got %+v", pinned.Mission.TeamID)
	}

	// No team_id: solo Agent path (team_id NULL) — design allows independent Agent.
	okSolo := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": wfData.Template.ID,
		"goal":                 "solo without team",
		"execute_now":          false,
	}).AssertStatus(http.StatusCreated)
	var solo struct {
		Mission struct {
			ID             string  `json:"id"`
			TeamID         *string `json:"team_id"`
			DefaultAgentID *string `json:"default_agent_id"`
		} `json:"mission"`
	}
	_ = json.Unmarshal(decodeEnv(t, okSolo.Body).Data, &solo)
	if solo.Mission.TeamID != nil {
		t.Fatalf("expected team_id NULL for solo, got %v", *solo.Mission.TeamID)
	}
	if solo.Mission.DefaultAgentID == nil || *solo.Mission.DefaultAgentID != outside {
		t.Fatalf("expected default_agent_id=%s, got %v", outside, solo.Mission.DefaultAgentID)
	}
}
