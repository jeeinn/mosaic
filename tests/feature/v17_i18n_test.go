package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"

	"mosaic/tests"
)

type registerLocalePayload struct {
	User struct {
		ID     string `json:"id"`
		Locale string `json:"locale"`
	} `json:"user"`
	Bootstrap struct {
		DefaultOrganizationID string `json:"default_organization_id"`
		DefaultWorkspaceID    string `json:"default_workspace_id"`
		DefaultProjectID      string `json:"default_project_id"`
		DefaultTeamID         string `json:"default_team_id"`
		DefaultAgentID        string `json:"default_agent_id"`
	} `json:"bootstrap"`
}

func TestV17RegisterLocaleValidationAndEnglishSeeds(t *testing.T) {
	client := tests.New(t)

	// 1. Default locale is zh-CN and seeds are Chinese.
	zh := client.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "ZhUser", "email": "zh@mosaic.dev", "password": "password123",
	}).AssertStatus(http.StatusCreated)
	zhEnv := decodeEnv(t, zh.Body)
	var zhData registerLocalePayload
	if err := json.Unmarshal(zhEnv.Data, &zhData); err != nil {
		t.Fatalf("decode zh register: %v", err)
	}
	if zhData.User.Locale != "zh-CN" {
		t.Fatalf("default locale = %q, want zh-CN", zhData.User.Locale)
	}

	// 2. Whitespace-only locale falls back to zh-CN; exact en-US provisions English seeds.
	client2 := tests.New(t)
	ws := client2.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "BlankLocale", "email": "blank@mosaic.dev", "password": "password123", "locale": "   ",
	}).AssertStatus(http.StatusCreated)
	var wsData registerLocalePayload
	if err := json.Unmarshal(decodeEnv(t, ws.Body).Data, &wsData); err != nil {
		t.Fatalf("decode blank register: %v", err)
	}
	if wsData.User.Locale != "zh-CN" {
		t.Fatalf("blank locale = %q, want zh-CN", wsData.User.Locale)
	}

	client3 := tests.New(t)
	en := client3.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "EnUser", "email": "en@mosaic.dev", "password": "password123", "locale": "en-US",
	}).AssertStatus(http.StatusCreated)
	var enData registerLocalePayload
	if err := json.Unmarshal(decodeEnv(t, en.Body).Data, &enData); err != nil {
		t.Fatalf("decode en register: %v", err)
	}
	if enData.User.Locale != "en-US" {
		t.Fatalf("locale = %q, want en-US", enData.User.Locale)
	}
	scoped := client3.WithHeader("X-Organization-ID", enData.Bootstrap.DefaultOrganizationID)
	checks := []struct{ path, want string }{
		{"/api/v1/organizations", "EnUser's Organization"},
		{"/api/v1/workspaces", "Default Workspace"},
		{"/api/v1/projects", "Default Project"},
		{"/api/v1/agents", "Default Research Agent"},
		{"/api/v1/teams", "Default Research Team"},
		{"/api/v1/workflows", "Default Research Flow"},
	}
	for _, c := range checks {
		res := scoped.GetJSON(c.path).AssertOK()
		if !strings.Contains(res.Body, c.want) {
			t.Fatalf("%s missing %q: %s", c.path, c.want, res.Body)
		}
	}

	// 3. Case-mismatched and unsupported locales are rejected without case folding.
	for _, bad := range []string{"en-us", "fr-FR"} {
		client4 := tests.New(t)
		res := client4.PostJSON("/api/v1/auth/register", map[string]string{
			"name": "BadLocale", "email": "bad@mosaic.dev", "password": "password123", "locale": bad,
		}).AssertStatus(http.StatusBadRequest)
		env := decodeEnv(t, res.Body)
		if env.Code != 20001 || env.Message == "" {
			t.Fatalf("locale %q should fail with invalid-arg message: %+v", bad, env)
		}
	}
}

func TestV17PreferencesUserScopedAndMessagesLocalized(t *testing.T) {
	client := tests.New(t)

	// Guest / unauthenticated requests always get zh-CN, ignoring Accept-Language.
	guest := tests.New(t)
	unauth := guest.WithHeader("Accept-Language", "en").GetJSON("/api/v1/auth/me").AssertStatus(http.StatusUnauthorized)
	unauthEnv := decodeEnv(t, unauth.Body)
	if unauthEnv.Message != "需要登录后才能继续。" {
		t.Fatalf("guest message = %q, want zh-CN", unauthEnv.Message)
	}
	guest.WithHeader("Accept-Language", "en").PatchJSON("/api/v1/auth/me/preferences", map[string]string{"locale": "en-US"}).
		AssertStatus(http.StatusUnauthorized)

	// Register zh-CN user, read defaults, switch to en-US and verify persistence + localized errors.
	reg := client.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "Prefs", "email": "prefs@mosaic.dev", "password": "password123",
	}).AssertStatus(http.StatusCreated)
	var data registerLocalePayload
	if err := json.Unmarshal(decodeEnv(t, reg.Body).Data, &data); err != nil {
		t.Fatalf("decode register: %v", err)
	}
	scoped := client.WithHeader("X-Organization-ID", data.Bootstrap.DefaultOrganizationID)

	prefs := scoped.GetJSON("/api/v1/auth/me/preferences").AssertOK()
	if !strings.Contains(prefs.Body, `"locale":"zh-CN"`) {
		t.Fatalf("default preferences: %s", prefs.Body)
	}

	// Invalid locale uses current locale (zh-CN) and returns CodeInvalidParam.
	badPatch := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"locale": "en-us"}).
		AssertStatus(http.StatusBadRequest)
	badEnv := decodeEnv(t, badPatch.Body)
	if badEnv.Code != 20001 || badEnv.Message != "请求参数无效。" {
		t.Fatalf("invalid locale patch: %+v", badEnv)
	}

	patched := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"locale": "en-US"}).AssertOK()
	if !strings.Contains(patched.Body, `"locale":"en-US"`) {
		t.Fatalf("patch response: %s", patched.Body)
	}
	me := scoped.GetJSON("/api/v1/auth/me").AssertOK()
	if !strings.Contains(me.Body, `"locale":"en-US"`) {
		t.Fatalf("/auth/me missing locale: %s", me.Body)
	}
	// Next request error message follows stored en-US.
	notFound := scoped.GetJSON("/api/v1/mission-runs/run_missing").AssertStatus(http.StatusNotFound)
	nEnv := decodeEnv(t, notFound.Body)
	if nEnv.Message != "Resource not found." {
		t.Fatalf("en-US error message = %q", nEnv.Message)
	}
	// Full page root template reflects locale.
	page := scoped.Get("/").AssertOK()
	if !strings.Contains(page.Body, `<html lang="en-US">`) {
		t.Fatalf("root html lang not en-US: %s", page.Body[:min(400, len(page.Body))])
	}

	// Invalid locale now uses en-US in the message.
	badEn := scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"locale": "fr-FR"}).
		AssertStatus(http.StatusBadRequest)
	if env := decodeEnv(t, badEn.Body); env.Message != "Invalid request parameters." {
		t.Fatalf("en-US invalid arg message = %q", env.Message)
	}

	// Logout + login keeps the preference.
	scoped.PostJSON("/api/v1/auth/logout", map[string]any{}).AssertOK()
	client.PostJSON("/api/v1/auth/login", map[string]string{"email": "prefs@mosaic.dev", "password": "password123"}).AssertOK()
	afterLogin := scoped.GetJSON("/api/v1/auth/me/preferences").AssertOK()
	if !strings.Contains(afterLogin.Body, `"locale":"en-US"`) {
		t.Fatalf("preference not persisted across login: %s", afterLogin.Body)
	}
}

func TestV17DuplicateEmailAndBadCredentialsAreSpecific(t *testing.T) {
	client := tests.New(t)
	body := map[string]string{
		"name": "Dup", "email": "dup@mosaic.dev", "password": "password123", "locale": "zh-CN",
	}
	client.PostJSON("/api/v1/auth/register", body).AssertStatus(http.StatusCreated)

	again := client.PostJSON("/api/v1/auth/register", body).AssertStatus(http.StatusBadRequest)
	if env := decodeEnv(t, again.Body); env.Code != 20001 || env.Message != "该邮箱已注册，请直接登录。" {
		t.Fatalf("duplicate register: %+v", env)
	}

	en := tests.New(t)
	enBody := map[string]string{
		"name": "DupEn", "email": "dup-en@mosaic.dev", "password": "password123", "locale": "en-US",
	}
	en.PostJSON("/api/v1/auth/register", enBody).AssertStatus(http.StatusCreated)
	againEn := en.PostJSON("/api/v1/auth/register", enBody).AssertStatus(http.StatusBadRequest)
	if env := decodeEnv(t, againEn.Body); env.Code != 20001 || env.Message != "This email is already registered. Log in instead." {
		t.Fatalf("duplicate register en-US: %+v", env)
	}

	bad := client.PostJSON("/api/v1/auth/login", map[string]string{
		"email": "dup@mosaic.dev", "password": "not-the-password",
	}).AssertStatus(http.StatusUnauthorized)
	if env := decodeEnv(t, bad.Body); env.Message != "邮箱或密码不正确。" {
		t.Fatalf("bad credentials: %+v", env)
	}
}

func TestV17PresetLocalizationAndSeedKeyReuse(t *testing.T) {
	client := tests.New(t)
	reg := client.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "PresetZh", "email": "preset-zh@mosaic.dev", "password": "password123",
	}).AssertStatus(http.StatusCreated)
	var data registerLocalePayload
	if err := json.Unmarshal(decodeEnv(t, reg.Body).Data, &data); err != nil {
		t.Fatalf("decode register: %v", err)
	}
	orgID := data.Bootstrap.DefaultOrganizationID
	scoped := client.WithHeader("X-Organization-ID", orgID)

	scoped.PostJSON("/api/v1/research/team-missions", map[string]string{"topic": "调研主题一"}).AssertStatus(http.StatusAccepted)
	agents := scoped.GetJSON("/api/v1/agents").AssertOK()
	if !strings.Contains(agents.Body, "调研规划智能体") || !strings.Contains(agents.Body, `"seed_key":"preset:research:agent:planner"`) {
		t.Fatalf("zh preset agent missing: %s", agents.Body)
	}
	teams := scoped.GetJSON("/api/v1/teams").AssertOK()
	if !strings.Contains(teams.Body, "Mosaic 调研智能体团队（5 个智能体）") || !strings.Contains(teams.Body, `"seed_key":"preset:research:team"`) {
		t.Fatalf("zh preset team missing: %s", teams.Body)
	}
	workflows := scoped.GetJSON("/api/v1/workflows").AssertOK()
	if !strings.Contains(workflows.Body, "调研 5 Agent + 人工确认") || !strings.Contains(workflows.Body, `"seed_key":"preset:research:workflow"`) {
		t.Fatalf("zh preset workflow missing: %s", workflows.Body)
	}

	ctx := client.Context()
	countPreset := func(table string) int64 {
		n, err := db.SelectOne[int64](ctx, `SELECT COUNT(*) FROM `+table+` WHERE organization_id = ? AND seed_key LIKE 'preset:research:%'`, orgID)
		if err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		return n
	}
	agentsBefore, teamsBefore, wfBefore := countPreset("agents"), countPreset("teams"), countPreset("workflow_templates")
	if agentsBefore != 5 || teamsBefore != 1 || wfBefore != 1 {
		t.Fatalf("preset counts = %d/%d/%d, want 5/1/1", agentsBefore, teamsBefore, wfBefore)
	}

	// Switch to en-US and run the same preset again: existing entities are reused, never renamed/duplicated.
	scoped.PatchJSON("/api/v1/auth/me/preferences", map[string]string{"locale": "en-US"}).AssertOK()
	scoped.PostJSON("/api/v1/research/team-missions", map[string]string{"topic": "second topic"}).AssertStatus(http.StatusAccepted)
	if got := countPreset("agents"); got != agentsBefore {
		t.Fatalf("agents after locale switch = %d, want %d", got, agentsBefore)
	}
	if got := countPreset("teams"); got != teamsBefore {
		t.Fatalf("teams after locale switch = %d, want %d", got, teamsBefore)
	}
	if got := countPreset("workflow_templates"); got != wfBefore {
		t.Fatalf("workflows after locale switch = %d, want %d", got, wfBefore)
	}
	agentsAfter := scoped.GetJSON("/api/v1/agents").AssertOK()
	if !strings.Contains(agentsAfter.Body, "调研规划智能体") || strings.Contains(agentsAfter.Body, "Research Planner") {
		t.Fatalf("existing preset agents should not be renamed: %s", agentsAfter.Body)
	}
}

func TestV17EnglishPresetProvisioning(t *testing.T) {
	client := tests.New(t)
	reg := client.PostJSON("/api/v1/auth/register", map[string]string{
		"name": "PresetEn", "email": "preset-en@mosaic.dev", "password": "password123", "locale": "en-US",
	}).AssertStatus(http.StatusCreated)
	var data registerLocalePayload
	if err := json.Unmarshal(decodeEnv(t, reg.Body).Data, &data); err != nil {
		t.Fatalf("decode register: %v", err)
	}
	scoped := client.WithHeader("X-Organization-ID", data.Bootstrap.DefaultOrganizationID)
	scoped.PostJSON("/api/v1/research/team-missions", map[string]string{"topic": "english topic"}).AssertStatus(http.StatusAccepted)
	agents := scoped.GetJSON("/api/v1/agents").AssertOK()
	if !strings.Contains(agents.Body, "Research Planner") {
		t.Fatalf("en preset agent missing: %s", agents.Body)
	}
	teams := scoped.GetJSON("/api/v1/teams").AssertOK()
	if !strings.Contains(teams.Body, "Mosaic Research Team (5 Agents)") {
		t.Fatalf("en preset team missing: %s", teams.Body)
	}
}

func TestV17DefaultWorkflowBackfillStampsKnownName(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "Stamp", "stamp@mosaic.dev", "password123")
	ctx := client.Context()
	orgID := user.Bootstrap.DefaultOrganizationID
	// Simulate a legacy archived default flow with no seed_key but a known name. Only the
	// bootstrap research flow is touched: the built-in development preset keeps its own row.
	if _, err := db.Exec(ctx,
		`UPDATE workflow_templates SET status = 'archived', name = '默认调研流程', seed_key = NULL
		  WHERE organization_id = ? AND seed_key = 'bootstrap:default_research_flow'`,
		orgID); err != nil {
		t.Fatalf("archive legacy flow: %v", err)
	}
	client.PostJSON("/api/v1/auth/login", map[string]string{
		"email": "stamp@mosaic.dev", "password": "password123",
	}).AssertOK()

	count, err := db.SelectOne[int64](ctx,
		`SELECT COUNT(*) FROM workflow_templates WHERE organization_id = ? AND seed_key = 'bootstrap:default_research_flow'`, orgID)
	if err != nil {
		t.Fatalf("count templates: %v", err)
	}
	if count != 1 {
		t.Fatalf("default research templates after backfill = %d, want 1 (stamp without inserting duplicate)", count)
	}
	key, err := db.SelectOne[string](ctx,
		`SELECT seed_key FROM workflow_templates WHERE organization_id = ? AND name = '默认调研流程'`, orgID)
	if err != nil {
		t.Fatalf("read stamped key: %v", err)
	}
	if key != "bootstrap:default_research_flow" {
		t.Fatalf("stamped seed_key = %q", key)
	}
}
