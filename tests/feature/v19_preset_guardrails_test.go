package feature_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"go.laravel.com/db"

	domagt "mosaic/domain/agent"
	"mosaic/domain/tenancy"
	"mosaic/services"
	"mosaic/tests"
)

// TestV19PresetGuardrailsOverride verifies the de-versioned preset contract:
//  1. preset scene agents use gateway-safe baseline defaults (300s / 64k tokens /
//     24 iterations / 32 tool calls);
//  2. a caller override is stored per-run in the RunSpec and can only raise
//     guardrails above the baseline at execution time (never lower, clamped to
//     server-side hard ceilings); live preset agents stay on baseline;
//  3. agents/teams/workflows are live rows without version tables: runs reference
//     the live team/agent IDs directly;
//  4. low/zero overrides are idempotent and never mutate shared preset entities;
//  5. live agent edits take effect immediately, and SyncPresetCatalog restores the
//     catalog definition on the live row.
func TestV19PresetGuardrailsOverride(t *testing.T) {
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	client := tests.New(t)
	user := registerUser(t, client, "PresetGuard", "preset-guard@mosaic.dev", "password123")
	orgID := user.Bootstrap.DefaultOrganizationID
	scoped := client.WithHeader("X-Organization-ID", orgID)
	ctx := client.Context()

	type presetResp struct {
		MissionRun struct {
			ID                string `json:"id"`
			TeamVersionID     string `json:"team_version_id"`
			WorkflowVersionID string `json:"workflow_version_id"`
		} `json:"mission_run"`
	}
	submit := func(path, topic, projectID string, policies map[string]any) presetResp {
		t.Helper()
		body := map[string]any{"topic": topic, "project_id": projectID}
		if policies != nil {
			body["policies"] = policies
		}
		res := scoped.PostJSON(path, body).AssertStatus(http.StatusAccepted)
		var out presetResp
		if err := json.Unmarshal(decodeEnv(t, res.Body).Data, &out); err != nil {
			t.Fatalf("decode submit response: %v\nbody=%s", err, res.Body)
		}
		if out.MissionRun.ID == "" {
			t.Fatalf("missing mission_run.id: %s", res.Body)
		}
		return out
	}
	readPolicies := func(agentID string) domagt.Policies {
		t.Helper()
		raw, err := db.SelectOne[string](ctx,
			`SELECT policies_json FROM agents WHERE organization_id = ? AND id = ?`, orgID, agentID)
		if err != nil {
			t.Fatalf("read policies for %s: %v", agentID, err)
		}
		var p domagt.Policies
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatalf("decode policies %q: %v", raw, err)
		}
		return p
	}
	agentIDBySeed := func(seedKey string) string {
		t.Helper()
		id, err := db.SelectOne[string](ctx, `SELECT id FROM agents WHERE organization_id = ? AND seed_key = ?`, orgID, seedKey)
		if err != nil {
			t.Fatalf("agent %s: %v", seedKey, err)
		}
		return id
	}
	teamIDBySeed := func(seedKey string) string {
		t.Helper()
		id, err := db.SelectOne[string](ctx, `SELECT id FROM teams WHERE organization_id = ? AND seed_key = ?`, orgID, seedKey)
		if err != nil {
			t.Fatalf("team %s: %v", seedKey, err)
		}
		return id
	}
	readRunSpec := func(runID string) map[string]any {
		t.Helper()
		raw, err := db.SelectOne[string](ctx, `SELECT spec_json FROM run_specs WHERE organization_id = ? AND mission_run_id = ?`, orgID, runID)
		if err != nil {
			t.Fatalf("run_specs snapshot missing: %v", err)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Fatalf("decode run spec: %v", err)
		}
		return out
	}

	const plannerSeed = "preset:research:agent:planner"
	const teamSeed = "preset:research:team"
	baseline := domagt.PresetPolicies([]string{"project.read"}, domagt.Policies{})

	// ---- 1) Raising override: stored per-run in RunSpec, live preset untouched ----
	run := submit("/api/v1/research/team-missions", "guardrail override", user.Bootstrap.DefaultProjectID, map[string]any{
		"max_duration_sec": 480,
		"max_tokens":       99999,
		"max_iterations":   28,
		"max_tool_calls":   999,
		"allowed_tools":    []string{"http.get"},
	})
	sharedAgentID := agentIDBySeed(plannerSeed)
	sharedTeamID := teamIDBySeed(teamSeed)
	if got := readPolicies(sharedAgentID); !reflect.DeepEqual(got, baseline) {
		t.Fatalf("preset planner baseline drifted: got %+v want %+v", got, baseline)
	}
	if run.MissionRun.TeamVersionID != sharedTeamID {
		t.Fatalf("run team id = %s, want live preset team %s", run.MissionRun.TeamVersionID, sharedTeamID)
	}
	if got := readPolicies(sharedAgentID); !reflect.DeepEqual(got, baseline) {
		t.Fatalf("shared preset agent mutated by override: got %+v want %+v", got, baseline)
	}
	// Root team node references the live team id; dispatched member references live agent id.
	rootTeamID, err := db.SelectOne[string](ctx, `SELECT team_id FROM work_items WHERE organization_id = ? AND mission_run_id = ? AND team_id <> '' LIMIT 1`, orgID, run.MissionRun.ID)
	if err != nil || rootTeamID != sharedTeamID {
		t.Fatalf("root work item team id = %q (err=%v), want %s", rootTeamID, err, sharedTeamID)
	}
	researcherID := agentIDBySeed("preset:research:agent:researcher")
	wiAgentID, err := db.SelectOne[string](ctx, `SELECT agent_id FROM work_items WHERE organization_id = ? AND mission_run_id = ? AND agent_id = ? LIMIT 1`, orgID, run.MissionRun.ID, researcherID)
	if err != nil || wiAgentID != researcherID {
		t.Fatalf("dispatched work item agent id = %q (err=%v), want %s", wiAgentID, err, researcherID)
	}

	spec := readRunSpec(run.MissionRun.ID)
	if got := spec["schema_version"]; got != float64(2) {
		t.Fatalf("run spec schema_version = %v, want 2", got)
	}
	if spec["workflow_template_id"] == "" || spec["workflow_template_id"] == nil {
		t.Fatalf("run spec missing workflow_template_id: %+v", spec)
	}
	for _, legacy := range []string{"team", "agents", "workflow_version_id"} {
		if _, exists := spec[legacy]; exists {
			t.Fatalf("de-versioned run spec must not contain legacy key %q: %+v", legacy, spec)
		}
	}
	overrideRaw, _ := spec["policy_override"].(map[string]any)
	if overrideRaw["max_duration_sec"] != float64(480) || overrideRaw["max_tokens"] != float64(64000) ||
		overrideRaw["max_iterations"] != float64(28) || overrideRaw["max_tool_calls"] != float64(32) {
		t.Fatalf("run spec policy_override = %+v", overrideRaw)
	}
	if tools, hasTools := overrideRaw["allowed_tools"]; hasTools && tools != nil {
		t.Fatalf("client tools must be stripped from run spec override: %+v", overrideRaw)
	}

	// ---- 2) Low positive override cannot weaken live baseline ----
	low := submit("/api/v1/research/team-missions", "low override probe", user.Bootstrap.DefaultProjectID, map[string]any{
		"max_duration_sec": 5,
		"max_tokens":       10,
		"max_iterations":   1,
		"max_tool_calls":   1,
	})
	if low.MissionRun.TeamVersionID != sharedTeamID {
		t.Fatalf("low override must reference live team %s, got %s", sharedTeamID, low.MissionRun.TeamVersionID)
	}
	if got := readPolicies(sharedAgentID); !reflect.DeepEqual(got, baseline) {
		t.Fatalf("baseline policies after low override = %+v want %+v", got, baseline)
	}

	// ---- 3) Zero override is idempotent ----
	baseRun := submit("/api/v1/research/team-missions", "guardrail baseline", user.Bootstrap.DefaultProjectID, nil)
	if baseRun.MissionRun.TeamVersionID != sharedTeamID {
		t.Fatalf("baseline run must reference live team %s, got %s", sharedTeamID, baseRun.MissionRun.TeamVersionID)
	}
	baseSpec := readRunSpec(baseRun.MissionRun.ID)
	if _, exists := baseSpec["policy_override"]; exists {
		t.Fatalf("baseline run should omit empty policy_override: %+v", baseSpec["policy_override"])
	}

	// ---- 4) Content & Development endpoints accept the same override contract ----
	content := submit("/api/v1/content/team-missions", "content override", user.Bootstrap.DefaultProjectID, map[string]any{
		"max_duration_sec": 420,
	})
	contentAgentID := agentIDBySeed("preset:content:agent:planner")
	contentTeamID := teamIDBySeed("preset:content:team")
	if content.MissionRun.TeamVersionID != contentTeamID {
		t.Fatalf("content run team id = %s, want %s", content.MissionRun.TeamVersionID, contentTeamID)
	}
	if got := readPolicies(contentAgentID); !reflect.DeepEqual(got, baseline) {
		t.Fatalf("shared content planner mutated: %+v", got)
	}
	contentSpec := readRunSpec(content.MissionRun.ID)
	contentOverride, _ := contentSpec["policy_override"].(map[string]any)
	if contentOverride["max_duration_sec"] != float64(420) {
		t.Fatalf("content run policy_override = %+v", contentOverride)
	}

	devProj := createDevelopmentProject(t, scoped, user.Bootstrap.DefaultWorkspaceID)
	repoURL := initLocalGitRepo(t)
	scoped.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": devProj,
		"clone_url":  repoURL,
	}).AssertStatus(http.StatusCreated)
	dev := submit("/api/v1/development/team-missions", "dev override", devProj, map[string]any{
		"max_iterations": 30,
	})
	scoped.PostJSON("/api/v1/mission-runs/"+dev.MissionRun.ID+"/cancel", map[string]string{"reason": "test cleanup"}).AssertStatus(http.StatusOK)
	devAgentID := agentIDBySeed("preset:development:agent:developer")
	devTeamID := teamIDBySeed("preset:development:team")
	if dev.MissionRun.TeamVersionID != devTeamID {
		t.Fatalf("development run team id = %s, want %s", dev.MissionRun.TeamVersionID, devTeamID)
	}
	if got := readPolicies(devAgentID); got.MaxIterations != baseline.MaxIterations || got.MaxDurationSec != baseline.MaxDurationSec {
		t.Fatalf("shared development developer mutated: %+v (baseline=%+v)", got, baseline)
	}
	devSpec := readRunSpec(dev.MissionRun.ID)
	devOverride, _ := devSpec["policy_override"].(map[string]any)
	if devOverride["max_iterations"] != float64(30) {
		t.Fatalf("development run policy_override = %+v", devOverride)
	}

	// ---- 5) Live Agent edits apply immediately (no versions); repair restores catalog ----
	scoped.PutJSON("/api/v1/quotas", map[string]any{
		"max_mission_cost_micro_usd": 50000000,
		"daily_model_calls":          1000,
		"max_concurrent_missions":    20,
	}).AssertOK()
	upd := scoped.PutJSON("/api/v1/agents/"+sharedAgentID, map[string]any{
		"instructions": "Updated preset guard instructions.",
		"model_name":   "default",
	})
	upd.AssertOK()
	var updBody struct {
		Agent struct {
			ID           string `json:"id"`
			Instructions string `json:"instructions"`
		} `json:"agent"`
	}
	if err := json.Unmarshal(decodeEnv(t, upd.Body).Data, &updBody); err != nil {
		t.Fatalf("decode update agent: %v", err)
	}
	if updBody.Agent.ID != sharedAgentID || updBody.Agent.Instructions != "Updated preset guard instructions." {
		t.Fatalf("update agent did not apply live edit: %+v", updBody.Agent)
	}
	liveInstr, err := db.SelectOne[string](ctx, `SELECT instructions FROM agents WHERE organization_id = ? AND id = ?`, orgID, sharedAgentID)
	if err != nil || liveInstr != "Updated preset guard instructions." {
		t.Fatalf("live agent instructions = %q (err=%v)", liveInstr, err)
	}
	readOnlyRun := submit("/api/v1/research/team-missions", "read-only preset submit", user.Bootstrap.DefaultProjectID, nil)
	if readOnlyRun.MissionRun.TeamVersionID != sharedTeamID {
		t.Fatalf("read-only run team id = %s, want live %s", readOnlyRun.MissionRun.TeamVersionID, sharedTeamID)
	}
	// Submit must not rewrite live preset agent edits.
	if got, _ := db.SelectOne[string](ctx, `SELECT instructions FROM agents WHERE organization_id = ? AND id = ?`, orgID, sharedAgentID); got != "Updated preset guard instructions." {
		t.Fatalf("normal submit must not overwrite live preset agent, got %q", got)
	}

	// Explicit admin/migration sync restores catalog definition on the live row.
	tc := tenancy.TenantContext{
		OrganizationID: orgID,
		WorkspaceID:    user.Bootstrap.DefaultWorkspaceID,
		UserID:         user.User.ID,
		Role:           tenancy.RoleOwner,
	}
	if err := services.From(ctx).Orchestrator.SyncPresetCatalog(ctx, tc, user.Bootstrap.DefaultWorkspaceID); err != nil {
		t.Fatalf("SyncPresetCatalog: %v", err)
	}
	if got := readPolicies(sharedAgentID); !reflect.DeepEqual(got, baseline) {
		t.Fatalf("repaired preset policy = %+v want %+v", got, baseline)
	}
	repairedInstr, err := db.SelectOne[string](ctx, `SELECT instructions FROM agents WHERE organization_id = ? AND id = ?`, orgID, sharedAgentID)
	if err != nil || repairedInstr == "Updated preset guard instructions." || repairedInstr == "" {
		t.Fatalf("SyncPresetCatalog did not restore catalog instructions: %q (err=%v)", repairedInstr, err)
	}
	repinRun := submit("/api/v1/research/team-missions", "guardrail repin", user.Bootstrap.DefaultProjectID, nil)
	if repinRun.MissionRun.TeamVersionID != sharedTeamID {
		t.Fatalf("run after sync team id = %s, want %s", repinRun.MissionRun.TeamVersionID, sharedTeamID)
	}
}

func toStrings(v any) []string {
	arr, _ := v.([]any)
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
