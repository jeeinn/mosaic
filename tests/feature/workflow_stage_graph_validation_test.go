package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"

	"mosaic/tests"
)

// TestWorkflowStageGraphValidation covers the blocking case where a saved workflow has multiple
// human approval stages and a stage depends_on one: it must be rejected when saving with a clear
// message (not accepted at save time and then failing mission submission with generic 20001).
func TestWorkflowStageGraphValidation(t *testing.T) {
	client := tests.New(t)
	user := registerUser(t, client, "GraphVal", "graph-val@mosaic.dev", "password123")
	agentID := user.Bootstrap.DefaultAgentID

	create := func(stages []map[string]any) (int, int, string) {
		t.Helper()
		res := client.PostJSON("/api/v1/workflows", map[string]any{
			"name":        "Graph Case",
			"description": "validation",
			"stages":      stages,
		})
		var env struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal([]byte(res.Body), &env)
		return res.Status, env.Code, env.Message
	}

	// 1) Multiple approval stages: rejected at creation with an actionable message.
	status, code, msg := create([]map[string]any{
		{"name": "planning", "required": true, "executor_kind": "agent", "agent_id": agentID},
		{"name": "human_approval", "required": true, "requires_approval": true},
		{"name": "develop", "required": true, "executor_kind": "agent", "agent_id": agentID},
		{"name": "human_approval", "required": true, "requires_approval": true},
	})
	if status != http.StatusBadRequest || code != 20001 || !strings.Contains(msg, "仅支持一个人工审批节点") {
		t.Fatalf("multiple approvals: status=%d code=%d msg=%q", status, code, msg)
	}

	// 2) Approval stage not last: rejected.
	status, code, msg = create([]map[string]any{
		{"name": "human_approval", "required": true, "requires_approval": true},
		{"name": "develop", "required": true, "executor_kind": "agent", "agent_id": agentID},
	})
	if status != http.StatusBadRequest || code != 20001 || !strings.Contains(msg, "最后一位") {
		t.Fatalf("approval not last: status=%d code=%d msg=%q", status, code, msg)
	}

	// 3) Duplicate executable stage names: rejected.
	status, code, msg = create([]map[string]any{
		{"name": "develop", "required": true, "executor_kind": "agent", "agent_id": agentID},
		{"name": "Develop", "required": true, "executor_kind": "agent", "agent_id": agentID},
	})
	if status != http.StatusBadRequest || code != 20001 || !strings.Contains(msg, "重复") {
		t.Fatalf("duplicate names: status=%d code=%d msg=%q", status, code, msg)
	}

	// 4) depends_on an approval stage: rejected (approval is a gate, not a DAG node).
	status, code, msg = create([]map[string]any{
		{"name": "planning", "required": true, "executor_kind": "agent", "agent_id": agentID},
		{"name": "develop", "required": true, "executor_kind": "agent", "agent_id": agentID, "depends_on": []string{"human_approval"}},
		{"name": "human_approval", "required": true, "requires_approval": true},
	})
	if status != http.StatusBadRequest || code != 20001 || !strings.Contains(msg, "不能依赖人工审批阶段") {
		t.Fatalf("depends on approval: status=%d code=%d msg=%q", status, code, msg)
	}

	// 5) depends_on a non-existent stage: rejected.
	status, code, msg = create([]map[string]any{
		{"name": "develop", "required": true, "executor_kind": "agent", "agent_id": agentID, "depends_on": []string{"missing"}},
	})
	if status != http.StatusBadRequest || code != 20001 || !strings.Contains(msg, "不存在的阶段") {
		t.Fatalf("unknown dependency: status=%d code=%d msg=%q", status, code, msg)
	}

	// 6) A valid graph with one final approval saves and can be submitted for a mission.
	res := client.PostJSON("/api/v1/workflows", map[string]any{
		"name":        "经典研发流程（有效）",
		"description": "planning -> develop -> review -> test -> human_approval",
		"stages": []map[string]any{
			{"name": "planning", "required": true, "executor_kind": "agent", "agent_id": agentID, "pause_after": true},
			{"name": "develop", "required": true, "executor_kind": "agent", "agent_id": agentID, "depends_on": []string{"planning"}},
			{"name": "review", "required": true, "executor_kind": "agent", "agent_id": agentID, "depends_on": []string{"develop"}, "pause_after": true},
			{"name": "test", "required": true, "executor_kind": "agent", "agent_id": agentID, "depends_on": []string{"review"}, "pause_after": true},
			{"name": "human_approval", "required": true, "requires_approval": true},
		},
	}).AssertStatus(http.StatusCreated)
	var wfOut struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	if err := json.Unmarshal(decodeEnv(t, res.Body).Data, &wfOut); err != nil || wfOut.Template.ID == "" {
		t.Fatalf("decode created workflow: %v body=%s", err, res.Body)
	}
	client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": wfOut.Template.ID,
		"goal":                 "验证有效工作流可正常提交",
		"entry_source":         "wizard",
		"scene_type":           "custom",
		"execute_now":          false,
	}).AssertStatus(http.StatusCreated)

	// 7) Legacy invalid template already stored (simulating the pre-fix row) fails submission
	// with the specific reason instead of the generic "请求参数无效。".
	legacyRes := client.PostJSON("/api/v1/workflows", map[string]any{
		"name":   "Legacy Broken",
		"stages": []map[string]any{{"name": "planning", "required": true, "executor_kind": "agent", "agent_id": agentID}},
	}).AssertStatus(http.StatusCreated)
	var legacyOut struct {
		Template struct {
			ID string `json:"id"`
		} `json:"template"`
	}
	_ = json.Unmarshal(decodeEnv(t, legacyRes.Body).Data, &legacyOut)
	brokenStages := `[{"name":"planning","required":true,"executor_kind":"agent","agent_id":"` + agentID + `"},{"name":"human_approval","required":true,"requires_approval":true},{"name":"develop","required":true,"executor_kind":"agent","agent_id":"` + agentID + `","depends_on":["human_approval"]},{"name":"human_approval","required":true,"requires_approval":true}]`
	if _, err := db.Exec(client.Context(), `UPDATE workflow_templates SET stages_json = ? WHERE id = ?`, brokenStages, legacyOut.Template.ID); err != nil {
		t.Fatalf("inject legacy broken stages: %v", err)
	}
	sub := client.PostJSON("/api/v1/team-missions", map[string]any{
		"project_id":           user.Bootstrap.DefaultProjectID,
		"workflow_template_id": legacyOut.Template.ID,
		"goal":                 "旧工作流应返回明确错误",
		"entry_source":         "wizard",
		"scene_type":           "custom",
		"execute_now":          false,
	}).AssertStatus(http.StatusBadRequest)
	var subEnv struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal([]byte(sub.Body), &subEnv)
	if subEnv.Code != 20001 || !strings.Contains(subEnv.Message, "仅支持一个人工审批节点") {
		t.Fatalf("legacy submit should explain the stage issue, got %s", sub.Body)
	}
}
