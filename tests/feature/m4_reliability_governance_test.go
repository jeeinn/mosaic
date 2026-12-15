package feature_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"mosaic/adapters/orm"
	"mosaic/domain/mission"
	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
	"mosaic/runtime/tools"
	"mosaic/services"
	"mosaic/tests"
)

type countingSideEffectTool struct {
	calls int
}

func (c *countingSideEffectTool) Spec() domrt.ToolSpec {
	return domrt.ToolSpec{
		Name:               "external.webhook.send",
		Description:        "Simulated irreversible external action",
		HasSideEffect:      true,
		RequiredPermission: "external.webhook.send",
		Timeout:            5 * time.Second,
	}
}

func (c *countingSideEffectTool) Execute(_ context.Context, _ tenancy.TenantContext, args map[string]any) (string, error) {
	c.calls++
	return "webhook-dispatched-ok", nil
}

func TestM4HumanApprovalAC06AndCancellation(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	user := registerUser(t, client, "Approver", "m4-apr@mosaic.dev", "password123")

	makeAgent := func(name string, allowed []string) string {
		res := client.PostJSON("/api/v1/agents", map[string]any{
			"name":         name,
			"instructions": "Work on stage " + name,
			"model_name":   "mock-mosaic-1",
			"policies":     map[string]any{"allowed_tools": allowed},
		}).AssertStatus(http.StatusCreated)
		var out struct {
			Agent struct {
				ID string `json:"id"`
			} `json:"agent"`
		}
		_ = json.Unmarshal(decodeEnv(t, res.Body).Data, &out)
		return out.Agent.ID
	}

	rID := makeAgent("Researcher", []string{"project.read"})
	wID := makeAgent("Writer", []string{"project.read", "artifact.markdown.create"})

	teamRes := client.PostJSON("/api/v1/teams", map[string]any{
		"workspace_id": user.Bootstrap.DefaultWorkspaceID,
		"name":         "Approval Team",
		"members": []map[string]any{
			{"agent_id": rID, "responsibility": "research", "enabled": true},
			{"agent_id": wID, "responsibility": "report", "enabled": true},
		},
	}).AssertStatus(http.StatusCreated)
	var teamOut struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(decodeEnv(t, teamRes.Body).Data, &teamOut)

	wfRes := client.PostJSON("/api/v1/workflows", map[string]any{
		"name": "Research with Human Gate",
		"stages": []map[string]any{
			{"name": "research", "required": true, "agent_id": rID},
			{"name": "report", "required": true, "agent_id": wID},
			{"name": "human_approval", "required": true, "requires_approval": true},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, wfRes.Body).Data, &wfOut)

	// 1. Launch Mission -> runs research & report, then pauses at waiting_approval (AC-06)
	subRes := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"team_id":              teamOut.Team.ID,
		"workflow_template_id": wfOut.Template.ID,
		"goal":                 "Evaluate durable workflow approval gates",
	}).AssertStatus(http.StatusAccepted)
	var subOut struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, subRes.Body).Data, &subOut)

	pausedRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	if !strings.Contains(pausedRes.Body, `"status":"waiting_approval"`) {
		t.Fatalf("AC-06 expected waiting_approval status, got: %s", pausedRes.Body)
	}

	// List pending approvals
	listRes := client.GetJSON("/api/v1/approvals").AssertOK()
	var aprList struct {
		Items []struct {
			ID          string `json:"id"`
			Status      string `json:"status"`
			IsFinalGate bool   `json:"is_final_gate"`
		} `json:"items"`
	}
	_ = json.Unmarshal(decodeEnv(t, listRes.Body).Data, &aprList)
	if len(aprList.Items) != 1 || aprList.Items[0].Status != "pending" || !aprList.Items[0].IsFinalGate {
		t.Fatalf("expected 1 pending final-gate approval, got: %+v", aprList.Items)
	}
	aprID := aprList.Items[0].ID

	// 2. Approve -> directly transitions waiting_approval -> completed + seals approval + verifies SHA-256 chain!
	client.PostJSON("/api/v1/approvals/"+aprID+"/decide", map[string]string{
		"decision": "approved",
		"note":     "Verified report quality, approved for delivery",
	}).AssertOK()

	doneRes := client.GetJSON("/api/v1/mission-runs/" + subOut.MissionRun.ID).AssertOK()
	var doneDetail struct {
		Mission struct {
			Status string `json:"status"`
		} `json:"mission"`
		MissionRun struct {
			Status string `json:"status"`
		} `json:"mission_run"`
		Integrity struct {
			Verified       bool     `json:"verified"`
			CheckedEntries int      `json:"checked_entries"`
			Issues         []string `json:"issues"`
		} `json:"integrity"`
	}
	_ = json.Unmarshal(decodeEnv(t, doneRes.Body).Data, &doneDetail)
	if doneDetail.Mission.Status != "completed" || doneDetail.MissionRun.Status != "completed" {
		t.Fatalf("AC-06 expected waiting_approval -> completed, got mission=%s run=%s", doneDetail.Mission.Status, doneDetail.MissionRun.Status)
	}
	if !doneDetail.Integrity.Verified {
		t.Fatalf("expected verified integrity chain after approval, issues=%v", doneDetail.Integrity.Issues)
	}

	// Sealed approval cannot be modified or deleted (DB trigger!)
	if _, err := db.Exec(ctx, `UPDATE approvals SET decision_note = 'tampered' WHERE id = ?`, aprID); err == nil || !strings.Contains(err.Error(), "append_only_violation") {
		t.Fatalf("expected append_only_violation updating sealed approval, got %v", err)
	}

	// 3. Second Mission -> test cooperative Cancellation from waiting_approval
	sub2 := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"team_id":              teamOut.Team.ID,
		"workflow_template_id": wfOut.Template.ID,
		"goal":                 "Mission to cancel while waiting",
	}).AssertStatus(http.StatusAccepted)
	var sub2Out struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, sub2.Body).Data, &sub2Out)

	cancelRes := client.PostJSON("/api/v1/mission-runs/"+sub2Out.MissionRun.ID+"/cancel", nil).AssertOK()
	if !strings.Contains(cancelRes.Body, `"status":"cancelled"`) {
		t.Fatalf("expected cancelled run status, got: %s", cancelRes.Body)
	}
}

func TestM4LeaseCrashRecoveryAC08AndSideEffectIdempotencyAC09(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	user := registerUser(t, client, "Reliability", "m4-rel@mosaic.dev", "password123")
	tc := tenancy.TenantContext{
		OrganizationID: user.Bootstrap.DefaultOrganizationID,
		WorkspaceID:    user.Bootstrap.DefaultWorkspaceID,
		UserID:         user.User.ID,
		Role:           tenancy.RoleOwner,
	}

	// 1. AC-08 & Demo C: Simulate a crashed Worker with an expired ExecutionLease on a running WorkItem
	now := time.Now().UTC()
	msnID := shared.NewID(shared.PrefixMission)
	runID := shared.NewID(shared.PrefixMissionRun)
	wiID := shared.NewID(shared.PrefixWorkItem)
	exeID := shared.NewID(shared.PrefixExecution)
	agtID := user.Bootstrap.DefaultAgentID

	var agtVerID string
	agt, err := orm.AgentRepository{}.FindByID(ctx, tc, agtID)
	if err != nil {
		t.Fatalf("find default agent: %v", err)
	}
	agtVerID = agt.CurrentVersionID

	msnRepo := orm.MissionRepository{}
	if err := msnRepo.CreateMissionBundle(ctx, tc,
		mission.Mission{ID: msnID, OrganizationID: tc.OrganizationID, ProjectID: user.Bootstrap.DefaultProjectID, Title: "Crash Recovery", Goal: "Recover", Status: mission.MissionRunning, Version: 1, CreatedByUserID: tc.UserID, CreatedAt: now, UpdatedAt: now},
		mission.MissionRun{ID: runID, OrganizationID: tc.OrganizationID, MissionID: msnID, Status: mission.RunRunning, Version: 1, AgentVersionID: agtVerID, CreatedAt: now, UpdatedAt: now},
		mission.WorkItem{ID: wiID, OrganizationID: tc.OrganizationID, MissionRunID: runID, Title: "Stuck Node", AgentID: agtID, AgentVersionID: agtVerID, DependsOnJSON: "[]", Status: mission.WorkItemRunning, Version: 1, CreatedAt: now, UpdatedAt: now},
		mission.Execution{ID: exeID, OrganizationID: tc.OrganizationID, MissionRunID: runID, WorkItemID: wiID, AgentVersionID: agtVerID, ModelProvider: "mock", ModelName: "mock-1", Status: mission.ExecutionRunning, Version: 1, InputJSON: "{}", ToolCallsJSON: "[]", CreatedAt: now, UpdatedAt: now},
	); err != nil {
		t.Fatalf("seed stuck bundle: %v", err)
	}

	leaseRepo := orm.LeaseRepository{}
	expiredAt := now.Add(-5 * time.Minute)
	acquired, attempt, err := leaseRepo.AcquireOrReclaim(ctx, tc, mission.ExecutionLease{
		WorkItemID:     wiID,
		OrganizationID: tc.OrganizationID,
		MissionRunID:   runID,
		ExecutionID:    exeID,
		LeaseOwner:     "dead-worker-pid-999",
		LeaseExpiresAt: expiredAt,
	}, now)
	if err != nil || !acquired || attempt != 1 {
		t.Fatalf("seed expired lease failed: acquired=%v attempt=%d err=%v", acquired, attempt, err)
	}

	// Trigger lease recovery via API
	recRes := client.PostJSON("/api/v1/recovery/leases", nil).AssertOK()
	if !strings.Contains(recRes.Body, wiID) || !strings.Contains(recRes.Body, `"expired_leases_found":1`) {
		t.Fatalf("AC-08 expected work_item %s recovered, got: %s", wiID, recRes.Body)
	}
	recoveredWI, err := msnRepo.FindWorkItem(ctx, tc, wiID)
	if err != nil || recoveredWI.Status != mission.WorkItemReady {
		t.Fatalf("AC-08 expected WorkItem reset to ready, got status=%v err=%v", recoveredWI.Status, err)
	}

	// 2. AC-09: Side-Effect Idempotency across retries
	spy := &countingSideEffectTool{}
	wrapped := tools.IdempotentToolWrapper{
		Inner:        spy,
		MissionRunID: runID,
		ExecutionID:  exeID,
		ScopeKey:     wiID,
		Repo:         orm.SideEffectRepository{},
	}
	args := map[string]any{"target": "https://hooks.example.com/notify", "event": "done"}
	out1, err := wrapped.Execute(ctx, tc, args)
	if err != nil {
		t.Fatalf("first side-effect call: %v", err)
	}
	// Retry after crash with a new ExecutionID but same WorkItem ScopeKey -> MUST NOT re-execute!
	wrapped.ExecutionID = shared.NewID(shared.PrefixExecution)
	out2, err := wrapped.Execute(ctx, tc, args)
	if err != nil {
		t.Fatalf("second side-effect call: %v", err)
	}
	if spy.calls != 1 || out1 != out2 {
		t.Fatalf("AC-09 VIOLATION: expected external side effect executed ONCE, got calls=%d out1=%q out2=%q", spy.calls, out1, out2)
	}
}

func TestM4QuotaEnforcementAC10AndIntegrityInspectionAC07(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	registerUser(t, client, "GovAdmin", "m4-gov@mosaic.dev", "password123")

	// 1. AC-10: Set daily_model_calls = 1, verify 1st mission passes and 2nd is blocked with 429!
	client.PutJSON("/api/v1/quotas", map[string]any{
		"max_mission_cost_micro_usd": 50000000,
		"daily_model_calls":          1,
		"max_concurrent_missions":    5,
	}).AssertOK()

	res1 := client.PostJSON("/api/v1/research/missions", map[string]string{
		"topic": "First research within quota",
	}).AssertStatus(http.StatusAccepted)
	var run1 struct {
		MissionRun struct {
			ID string `json:"id"`
		} `json:"mission_run"`
	}
	_ = json.Unmarshal(decodeEnv(t, res1.Body).Data, &run1)

	// 2nd mission MUST hit daily model call quota -> 429 Too Many Requests
	client.PostJSON("/api/v1/quick-ask", map[string]string{
		"prompt": "Second call exceeding quota",
	}).AssertStatus(http.StatusTooManyRequests)

	// 2. AC-07: Rate-limited read-only integrity inspection sweep — enqueue then poll (V1.5-S3)
	chkClean := client.PostJSON("/api/v1/integrity-checks", map[string]any{
		"batch_size": 2,
		"sleep_ms":   1,
	}).AssertStatus(http.StatusAccepted)
	cleanID := integrityCheckID(t, chkClean.Body)
	cleanPoll := client.GetJSON("/api/v1/integrity-checks/" + cleanID).AssertOK()
	if !strings.Contains(cleanPoll.Body, `"status":"completed"`) || !strings.Contains(cleanPoll.Body, `"tampered_runs":0`) {
		t.Fatalf("expected clean integrity inspection, got: %s", cleanPoll.Body)
	}

	// Tamper artifact on disk -> inspection must flag tampered_runs: 1 and write high-priority AuditLog!
	detailRes := client.GetJSON("/api/v1/mission-runs/" + run1.MissionRun.ID).AssertOK()
	var detail struct {
		Artifacts []struct {
			StoragePath string `json:"storage_path"`
		} `json:"artifacts"`
	}
	_ = json.Unmarshal(decodeEnv(t, detailRes.Body).Data, &detail)
	if len(detail.Artifacts) == 0 {
		t.Fatalf("expected artifact from first research run")
	}
	if _, _, err := services.From(ctx).Storage.Put(ctx, detail.Artifacts[0].StoragePath, strings.NewReader("CORRUPTED")); err != nil {
		t.Fatalf("tamper file: %v", err)
	}

	chkTampered := client.PostJSON("/api/v1/integrity-checks", map[string]any{
		"batch_size": 2,
		"sleep_ms":   1,
	}).AssertStatus(http.StatusAccepted)
	tamperedID := integrityCheckID(t, chkTampered.Body)
	tamperedPoll := client.GetJSON("/api/v1/integrity-checks/" + tamperedID).AssertOK()
	if !strings.Contains(tamperedPoll.Body, `"status":"tampered"`) || !strings.Contains(tamperedPoll.Body, `"tampered_runs":1`) {
		t.Fatalf("expected inspection to detect tampered run, got: %s", tamperedPoll.Body)
	}

	auditRes := client.GetJSON("/api/v1/audit-logs").AssertOK()
	if !strings.Contains(auditRes.Body, `"integrity.tampering_detected"`) {
		t.Fatalf("expected high-priority audit log on tampering detection, got: %s", auditRes.Body)
	}
}

// integrityCheckID extracts check_id from a 202 enqueue response.
func integrityCheckID(t *testing.T, body string) string {
	t.Helper()
	var out struct {
		CheckID string `json:"check_id"`
	}
	if err := json.Unmarshal(decodeEnv(t, body).Data, &out); err != nil || out.CheckID == "" {
		t.Fatalf("expected check_id in enqueue response, got: %s", body)
	}
	return out.CheckID
}
