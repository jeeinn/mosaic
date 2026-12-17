package feature_test

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"go.laravel.com/db"

	"mosaic/tests"
)

// TestBuiltinDevelopmentPresetSeededOnRegistration locks the out-of-box contract:
// a fresh account gets the built-in development preset (Architect / Programmer / Tester /
// Reviewer agents with production prompts, team, workflow) in its default workspace, linked to
// its default project, plus a default built-in Mock LLM provider - and no duplicates on re-login.
func TestBuiltinDevelopmentPresetSeededOnRegistration(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "BuiltinDev", "builtin-dev@mosaic.dev", "password123")
	orgID := user.Bootstrap.DefaultOrganizationID
	ctx := client.Context()
	scoped := client.WithHeader("X-Organization-ID", orgID)

	// 1) Default Mock LLM provider exists and is the organization default.
	provRes := scoped.GetJSON("/api/v1/model-providers").AssertOK()
	var provPage struct {
		Items []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			ProviderType string `json:"provider_type"`
			DefaultModel string `json:"default_model"`
			IsDefault    bool   `json:"is_default"`
			Status       string `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, provRes.Body).Data, &provPage); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	if len(provPage.Items) != 1 {
		t.Fatalf("model providers = %d, want 1 built-in mock provider: %s", len(provPage.Items), provRes.Body)
	}
	prov := provPage.Items[0]
	if prov.Name != "内置测试模型" || prov.ProviderType != "mock" || prov.DefaultModel != "mock-mosaic-1" || !prov.IsDefault || prov.Status != "active" {
		t.Fatalf("unexpected built-in provider: %+v", prov)
	}

	// 2) Four development agents with production prompts and per-role tool whitelists.
	type agentRow struct {
		ID              string `json:"id"`
		Name            string `json:"name"`
		Instructions    string `json:"instructions"`
		PoliciesJSON    string `json:"policies_json"`
		SeedKey         string `json:"seed_key"`
		ModelName       string `json:"model_name"`
		ModelProviderID string `json:"model_provider_id"`
	}
	agentsRes := scoped.GetJSON("/api/v1/agents").AssertOK()
	var agentsPage struct {
		Items []agentRow `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, agentsRes.Body).Data, &agentsPage); err != nil {
		t.Fatalf("decode agents: %v", err)
	}
	bySeed := map[string]agentRow{}
	for _, a := range agentsPage.Items {
		if strings.HasPrefix(a.SeedKey, "preset:development:agent:") {
			bySeed[a.SeedKey] = a
		}
	}
	wantAgents := map[string]struct {
		name      string
		tool      string
		forbidden string
		promptKey string
	}{
		"preset:development:agent:planner":   {name: "研发架构师智能体", tool: "project.read", forbidden: "artifact.markdown.create", promptKey: "架构师"},
		"preset:development:agent:developer": {name: "研发程序员智能体", tool: "artifact.markdown.create", forbidden: "sandbox.test.run", promptKey: "程序员"},
		"preset:development:agent:tester":    {name: "研发测试智能体", tool: "sandbox.test.run", forbidden: "artifact.markdown.create", promptKey: "测试工程师"},
		"preset:development:agent:reviewer":  {name: "研发评审智能体", tool: "project.read", forbidden: "sandbox.test.run", promptKey: "评审"},
	}
	if len(bySeed) != len(wantAgents) {
		t.Fatalf("development preset agents = %d, want %d: %s", len(bySeed), len(wantAgents), agentsRes.Body)
	}
	for seed, want := range wantAgents {
		row, ok := bySeed[seed]
		if !ok {
			t.Fatalf("missing preset agent %s", seed)
		}
		if row.Name != want.name {
			t.Fatalf("%s name = %q, want %q", seed, row.Name, want.name)
		}
		if !strings.Contains(row.Instructions, want.promptKey) || len([]rune(row.Instructions)) < 120 {
			t.Fatalf("%s instructions are not production-grade: %q", seed, row.Instructions)
		}
		if !strings.Contains(row.PoliciesJSON, `"`+want.tool+`"`) || strings.Contains(row.PoliciesJSON, `"`+want.forbidden+`"`) {
			t.Fatalf("%s policies mismatch: %s", seed, row.PoliciesJSON)
		}
		if row.ModelName != "default" || row.ModelProviderID != "" {
			t.Fatalf("%s should follow the organization default provider, got model=%q provider=%q", seed, row.ModelName, row.ModelProviderID)
		}
	}

	// 3) Team + workflow rows and their seed keys.
	teamID, err := db.SelectOne[string](ctx, `SELECT id FROM teams WHERE organization_id = ? AND seed_key = 'preset:development:team' AND status = 'active'`, orgID)
	if err != nil {
		t.Fatalf("development preset team missing: %v", err)
	}
	leadID, err := db.SelectOne[string](ctx, `SELECT lead_agent_id FROM teams WHERE organization_id = ? AND id = ?`, orgID, teamID)
	if err != nil {
		t.Fatalf("read team lead: %v", err)
	}
	if leadID != bySeed["preset:development:agent:planner"].ID {
		t.Fatalf("team lead = %s, want architect %s", leadID, bySeed["preset:development:agent:planner"].ID)
	}
	teamWS, err := db.SelectOne[string](ctx, `SELECT workspace_id FROM teams WHERE organization_id = ? AND id = ?`, orgID, teamID)
	if err != nil || teamWS != user.Bootstrap.DefaultWorkspaceID {
		t.Fatalf("team workspace = %q (err=%v), want default workspace %s", teamWS, err, user.Bootstrap.DefaultWorkspaceID)
	}

	wfID, err := db.SelectOne[string](ctx, `SELECT id FROM workflow_templates WHERE organization_id = ? AND seed_key = 'preset:development:workflow' AND status = 'active'`, orgID)
	if err != nil {
		t.Fatalf("development preset workflow missing: %v", err)
	}
	stagesRaw, err := db.SelectOne[string](ctx, `SELECT stages_json FROM workflow_templates WHERE organization_id = ? AND id = ?`, orgID, wfID)
	if err != nil {
		t.Fatalf("read workflow stages: %v", err)
	}
	var stages []struct {
		Name             string `json:"name"`
		ExecutorKind     string `json:"executor_kind"`
		TeamID           string `json:"team_id"`
		StageRole        string `json:"stage_role"`
		RequiresApproval bool   `json:"requires_approval"`
		AgentID          string `json:"agent_id"`
	}
	if err := json.Unmarshal([]byte(stagesRaw), &stages); err != nil {
		t.Fatalf("decode workflow stages: %v", err)
	}
	if len(stages) != 2 || stages[0].ExecutorKind != "team" || stages[0].TeamID != teamID || stages[0].StageRole != "develop" ||
		!stages[1].RequiresApproval || stages[1].AgentID != "" || stages[1].TeamID != "" {
		t.Fatalf("unexpected development preset stages: %s", stagesRaw)
	}

	// 4) Linked to the default project (not a new workspace/project).
	linked, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM project_teams WHERE organization_id = ? AND project_id = ? AND team_id = ?`, orgID, user.Bootstrap.DefaultProjectID, teamID)
	if err != nil || linked != 1 {
		t.Fatalf("project_teams link = %d (err=%v), want 1 (default project <-> development preset team)", linked, err)
	}
	workspaces, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM workspaces WHERE organization_id = ?`, orgID)
	if err != nil || workspaces != 1 {
		t.Fatalf("workspaces = %d (err=%v), want 1 default workspace untouched", workspaces, err)
	}

	// 5) Default research flow stays first in the wizard list; re-login creates no duplicates.
	wfPage := struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}{}
	wfRes := scoped.GetJSON("/api/v1/workflows").AssertOK()
	if err := json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wfPage); err != nil || len(wfPage.Items) < 2 {
		t.Fatalf("expected default research flow + development preset workflow: %s (err=%v)", wfRes.Body, err)
	}
	if wfPage.Items[0].Name != "默认调研流程" {
		t.Fatalf("first workflow = %q, want 默认调研流程", wfPage.Items[0].Name)
	}

	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "builtin-dev@mosaic.dev", "password": "password123"}).AssertOK()
	agentCount, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM agents WHERE organization_id = ? AND seed_key LIKE 'preset:development:%'`, orgID)
	if err != nil || agentCount != 4 {
		t.Fatalf("development agents after re-login = %d (err=%v), want 4", agentCount, err)
	}
	teamCount, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM teams WHERE organization_id = ? AND seed_key = 'preset:development:team'`, orgID)
	if err != nil || teamCount != 1 {
		t.Fatalf("development teams after re-login = %d (err=%v), want 1", teamCount, err)
	}
	provCount, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM model_providers WHERE organization_id = ?`, orgID)
	if err != nil || provCount != 1 {
		t.Fatalf("model providers after re-login = %d (err=%v), want 1", provCount, err)
	}
}

// TestBuiltinPresetsBackfillOnLoginAndSeeder covers existing accounts: rows missing from a legacy
// database are recreated idempotently on the next login and by `db:seed builtin_presets`.
func TestBuiltinPresetsBackfillOnLoginAndSeeder(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "LegacyDev", "legacy-dev@mosaic.dev", "password123")
	orgID := user.Bootstrap.DefaultOrganizationID
	ctx := client.Context()

	// Simulate an account bootstrapped before built-in presets / mock provider existed.
	for _, q := range []string{
		`DELETE FROM project_teams WHERE organization_id = ?`,
		`DELETE FROM workflow_templates WHERE organization_id = ? AND seed_key LIKE 'preset:development:%'`,
		`DELETE FROM teams WHERE organization_id = ? AND seed_key = 'preset:development:team'`,
		`DELETE FROM agents WHERE organization_id = ? AND seed_key LIKE 'preset:development:%'`,
		`DELETE FROM model_providers WHERE organization_id = ?`,
	} {
		if _, err := db.Exec(ctx, q, orgID); err != nil {
			t.Fatalf("simulate legacy org (%s): %v", q, err)
		}
	}

	// Next login self-heals into the default workspace / default project.
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "legacy-dev@mosaic.dev", "password": "password123"}).AssertOK()
	scoped := client.WithHeader("X-Organization-ID", orgID)
	if res := scoped.GetJSON("/api/v1/agents").AssertOK(); !strings.Contains(res.Body, "研发架构师智能体") {
		t.Fatalf("login backfill did not restore development preset agents: %s", res.Body)
	}
	if res := scoped.GetJSON("/api/v1/model-providers").AssertOK(); !strings.Contains(res.Body, "内置测试模型") {
		t.Fatalf("login backfill did not restore built-in mock provider: %s", res.Body)
	}

	// Remove again and run the CLI seeder path twice: first run backfills, second is a no-op.
	for _, q := range []string{
		`DELETE FROM project_teams WHERE organization_id = ?`,
		`DELETE FROM workflow_templates WHERE organization_id = ? AND seed_key LIKE 'preset:development:%'`,
		`DELETE FROM teams WHERE organization_id = ? AND seed_key = 'preset:development:team'`,
		`DELETE FROM agents WHERE organization_id = ? AND seed_key LIKE 'preset:development:%'`,
		`DELETE FROM model_providers WHERE organization_id = ?`,
	} {
		if _, err := db.Exec(ctx, q, orgID); err != nil {
			t.Fatalf("reset before seeding: %v", err)
		}
	}
	client.Seed("builtin_presets")
	client.Seed("builtin_presets")

	counts := func() (agents, teams, workflows, links, providers int64) {
		t.Helper()
		var err error
		agents, err = db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM agents WHERE organization_id = ? AND seed_key LIKE 'preset:development:%'`, orgID)
		if err != nil {
			t.Fatalf("count agents: %v", err)
		}
		teams, err = db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM teams WHERE organization_id = ? AND seed_key = 'preset:development:team'`, orgID)
		if err != nil {
			t.Fatalf("count teams: %v", err)
		}
		workflows, err = db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM workflow_templates WHERE organization_id = ? AND seed_key LIKE 'preset:development:%'`, orgID)
		if err != nil {
			t.Fatalf("count workflows: %v", err)
		}
		links, err = db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM project_teams WHERE organization_id = ? AND project_id = ?`, orgID, user.Bootstrap.DefaultProjectID)
		if err != nil {
			t.Fatalf("count links: %v", err)
		}
		providers, err = db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM model_providers WHERE organization_id = ?`, orgID)
		if err != nil {
			t.Fatalf("count providers: %v", err)
		}
		return
	}
	agents, teams, workflows, links, providers := counts()
	if agents != 4 || teams != 1 || workflows != 1 || links != 1 || providers != 1 {
		t.Fatalf("after db:seed builtin_presets: agents=%d teams=%d workflows=%d links=%d providers=%d, want 4/1/1/1/1", agents, teams, workflows, links, providers)
	}
}

// TestBuiltinPresetsSeederEmptyDatabaseAndRealProviderGuard covers two edge cases:
// running the seeder on a fresh database is a no-op, and an organization that already has a real
// model provider never receives the built-in mock provider (the user's LLM config wins).
func TestBuiltinPresetsSeederEmptyDatabaseAndRealProviderGuard(t *testing.T) {
	client := tests.New(t)
	client.Seed("builtin_presets") // no accounts yet: must succeed without creating demo data

	count, err := db.SelectOne[int64](client.Context(), `SELECT COUNT(*) FROM users`)
	if err != nil || count != 0 {
		t.Fatalf("empty-database seed must not create users, got %d (err=%v)", count, err)
	}

	user := registerUser(t, client, "RealLLM", "real-llm@mosaic.dev", "password123")
	orgID := user.Bootstrap.DefaultOrganizationID
	ctx := client.Context()

	// Replace the built-in mock provider with a user-configured real provider.
	if _, err := db.Exec(ctx, `DELETE FROM model_providers WHERE organization_id = ?`, orgID); err != nil {
		t.Fatalf("delete seeded mock provider: %v", err)
	}
	secRes := client.PostJSON("/api/v1/secrets", map[string]string{
		"name":          "real-llm-key",
		"provider_type": "openai",
		"value":         "sk-real-example-key-0000",
	}).AssertStatus(http.StatusCreated)
	var sec struct {
		SecretID string `json:"secret_id"`
	}
	if err := json.Unmarshal(decodeEnv(t, secRes.Body).Data, &sec); err != nil {
		t.Fatalf("decode secret: %v", err)
	}
	client.PostJSON("/api/v1/model-providers", map[string]any{
		"name":          "我的真实模型",
		"provider_type": "openai",
		"base_url":      "https://api.example.com/v1",
		"default_model": "gpt-4o-mini",
		"secret_id":     sec.SecretID,
		"is_default":    true,
	}).AssertStatus(http.StatusCreated)

	// Both login self-heal and the seeder must leave the real provider as the only one.
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "real-llm@mosaic.dev", "password": "password123"}).AssertOK()
	client.Seed("builtin_presets")

	rows, err := db.Select[struct {
		Name         string `db:"name"`
		ProviderType string `db:"provider_type"`
		IsDefault    int64  `db:"is_default"`
	}](ctx, `SELECT name, provider_type, is_default FROM model_providers WHERE organization_id = ?`, orgID)
	if err != nil {
		t.Fatalf("list providers: %v", err)
	}
	for _, r := range rows {
		if r.ProviderType == "mock" {
			t.Fatalf("built-in mock provider must not be injected when the org already has a real provider: %+v", rows)
		}
	}
	if len(rows) != 1 || rows[0].Name != "我的真实模型" || rows[0].IsDefault != 1 {
		t.Fatalf("real provider must stay the default and the only provider, got %+v", rows)
	}
}

// TestBuiltinDevelopmentPresetRunsOutOfBoxWithMock walks the exact wizard path a brand-new user
// takes: register -> (built-in dev team/workflow + built-in mock LLM already exist in the default
// workspace/project) -> attach a repo to the DEFAULT project -> submit /api/v1/team-missions with
// the development preset workflow -> 4 mock agents run -> change.patch reaches waiting_approval ->
// approve -> completed with verified integrity.
func TestBuiltinDevelopmentPresetRunsOutOfBoxWithMock(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal("git is required for the read-only clone")
	}
	t.Setenv("MOSAIC_ALLOW_FILE_GIT", "1")
	client := tests.New(t)
	user := registerUser(t, client, "OutOfBoxDev", "out-of-box-dev@mosaic.dev", "password123")
	scoped := client.WithHeader("X-Organization-ID", user.Bootstrap.DefaultOrganizationID)

	// Bind a local git repo to the DEFAULT project; no extra project/team/workflow setup needed.
	scoped.PostJSON("/api/v1/project-repos", map[string]string{
		"project_id": user.Bootstrap.DefaultProjectID,
		"clone_url":  initLocalGitRepo(t),
	}).AssertStatus(http.StatusCreated)

	wfRes := scoped.GetJSON("/api/v1/workflows").AssertOK()
	var wfPage struct {
		Items []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			SeedKey string `json:"seed_key"`
		} `json:"items"`
	}
	if err := json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wfPage); err != nil {
		t.Fatalf("decode workflows: %v", err)
	}
	devWorkflowID := ""
	for _, w := range wfPage.Items {
		if w.SeedKey == "preset:development:workflow" {
			devWorkflowID = w.ID
		}
	}
	if devWorkflowID == "" {
		t.Fatalf("wizard workflow list is missing the built-in development preset: %s", wfRes.Body)
	}

	subRes := scoped.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": devWorkflowID,
		"goal":                 "为健康检查增加单元测试并保持现有行为",
		"entry_source":         "wizard",
		"scene_type":           "custom",
		"execute_now":          true,
	}).AssertStatus(http.StatusAccepted)
	var sub struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	if err := json.Unmarshal(decodeEnv(t, subRes.Body).Data, &sub); err != nil || sub.MissionRun.ID == "" {
		t.Fatalf("decode submit: %v body=%s", err, subRes.Body)
	}

	detailRes := scoped.GetJSON("/api/v1/mission-runs/" + sub.MissionRun.ID).AssertOK()
	var detail struct {
		MissionRun struct {
			Status         string `json:"status"`
			TeamVersionID  string `json:"team_version_id"`
			WorkflowVerion string `json:"workflow_version_id"`
		} `json:"mission_run"`
		Snapshot struct {
			TeamVersionID       string `json:"team_version_id"`
			AgentVersionIDsJSON string `json:"agent_version_ids_json"`
		} `json:"snapshot"`
		WorkItems []struct {
			NodeKey   string `json:"node_key"`
			StageName string `json:"stage_name"`
			Step      string `json:"step"`
			Title     string `json:"title"`
			Status    string `json:"status"`
		} `json:"work_items"`
		Executions []struct {
			AgentVersionID string `json:"agent_version_id"`
			OutputText     string `json:"output_text"`
		} `json:"executions"`
		Approvals []struct {
			ID string `json:"id"`
		} `json:"approvals"`
		Artifacts []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			ArtifactType string `json:"artifact_type"`
		} `json:"artifacts"`
		Integrity struct {
			Verified bool `json:"verified"`
		} `json:"integrity"`
	}
	if err := json.Unmarshal(decodeEnv(t, detailRes.Body).Data, &detail); err != nil {
		t.Fatalf("decode detail: %v body=%s", err, detailRes.Body)
	}
	if detail.MissionRun.Status != "waiting_approval" {
		t.Fatalf("status = %q, want waiting_approval; body=%s", detail.MissionRun.Status, detailRes.Body)
	}
	agentIDs := map[string]bool{}
	for _, ex := range detail.Executions {
		agentIDs[ex.AgentVersionID] = true
	}
	if len(agentIDs) != 4 || len(detail.Approvals) != 1 || !detail.Integrity.Verified {
		t.Fatalf("agents=%d approvals=%d integrity=%+v", len(agentIDs), len(detail.Approvals), detail.Integrity)
	}
	if len(detail.Artifacts) != 1 || detail.Artifacts[0].ArtifactType != "code_patch" {
		t.Fatalf("artifacts = %+v, want one code_patch", detail.Artifacts)
	}

	// #2: snapshot identifies the real team and all four development agents.
	var snapAgents []string
	if err := json.Unmarshal([]byte(detail.Snapshot.AgentVersionIDsJSON), &snapAgents); err != nil || len(snapAgents) != 4 {
		t.Fatalf("snapshot agent ids = %q err=%v, want 4 team agents", detail.Snapshot.AgentVersionIDsJSON, err)
	}
	if detail.Snapshot.TeamVersionID == "" || detail.Snapshot.TeamVersionID != detail.MissionRun.TeamVersionID {
		t.Fatalf("snapshot team %q != mission team %q", detail.Snapshot.TeamVersionID, detail.MissionRun.TeamVersionID)
	}

	// #4: the mock team lead rules the development roles to execute in order: develop -> test -> review.
	execTitles := map[string]string{}
	for _, wi := range detail.WorkItems {
		if wi.Step == "execute" {
			execTitles[wi.NodeKey] = wi.Title
			if wi.Status != "succeeded" {
				t.Fatalf("execute step %s status = %q, want succeeded", wi.Title, wi.Status)
			}
		}
	}
	orderedTitles := []string{execTitles["stage_01_team/execute/01"], execTitles["stage_01_team/execute/02"], execTitles["stage_01_team/execute/03"]}
	wantTitles := []string{"执行：开发", "执行：测试", "执行：评审"}
	for i, want := range wantTitles {
		if orderedTitles[i] != want {
			t.Fatalf("execute step %d title = %q, want %q (all=%v)", i+1, orderedTitles[i], want, execTitles)
		}
	}
	patch := scoped.Get("/api/v1/artifacts/" + detail.Artifacts[0].ID + "/download").AssertOK().Body
	for _, want := range []string{"变更说明", "diff --git"} {
		if !strings.Contains(patch, want) {
			t.Fatalf("patch missing %q:\n%s", want, patch)
		}
	}

	// Reviewer / member mock outputs must be human-readable (no leaked protocol markers),
	// and delivery receipts must not be appended to answer text (#3).
	for _, ex := range detail.Executions {
		for _, leaked := range []string{"TEAM_MEMBER_ADVICE", "TEAM_STAGE_EXECUTE", "TEAM_LEAD_RULING"} {
			if strings.Contains(ex.OutputText, leaked) {
				t.Fatalf("execution output leaked protocol marker %s: %q", leaked, ex.OutputText)
			}
		}
		if strings.Contains(ex.OutputText, "交付产物回执") || strings.Contains(ex.OutputText, "测试输出回执") {
			t.Fatalf("execution output still embeds delivery receipt: %q", ex.OutputText)
		}
	}

	scoped.PostJSON("/api/v1/approvals/"+detail.Approvals[0].ID+"/decide", map[string]string{
		"decision": "approved",
	}).AssertOK()
	finalRes := scoped.GetJSON("/api/v1/mission-runs/" + sub.MissionRun.ID).AssertOK()
	var final struct {
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		Integrity struct {
			Verified bool `json:"verified"`
		} `json:"integrity"`
	}
	if err := json.Unmarshal(decodeEnv(t, finalRes.Body).Data, &final); err != nil {
		t.Fatalf("decode final: %v", err)
	}
	if final.MissionRun.Status != "completed" || !final.Integrity.Verified {
		t.Fatalf("final status=%q integrity=%+v", final.MissionRun.Status, final.Integrity)
	}
}
