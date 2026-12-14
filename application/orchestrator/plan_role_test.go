package orchestrator

import (
	"testing"

	domtm "mosaic/domain/team"
	domwf "mosaic/domain/workflow"
)

func testMembers() []domtm.MemberSpec {
	return []domtm.MemberSpec{
		{AgentID: "agt_1", AgentVersionID: "agv_1", Responsibility: "research"},
		{AgentID: "agt_2", AgentVersionID: "agv_2", Responsibility: "writing"},
	}
}

// 改名不影响语义：显式 stage_role 必须原样落到 PlanNode.Role。
func TestBuildDefaultDAGPlanKeepsExplicitRole(t *testing.T) {
	plan := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "研究", StageRole: domwf.RoleResearch, AgentID: "agt_1"},
		{Name: "验证", StageRole: domwf.RoleTest, AgentID: "agt_2"},
	})
	if len(plan.Nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(plan.Nodes))
	}
	if plan.Nodes[0].Role != domwf.RoleResearch || plan.Nodes[1].Role != domwf.RoleTest {
		t.Fatalf("roles not preserved: %+v", []string{plan.Nodes[0].Role, plan.Nodes[1].Role})
	}
	if plan.Nodes[1].Stage != "验证" {
		t.Fatalf("stage name must stay as given for display, got %q", plan.Nodes[1].Stage)
	}
}

// 旧版本 stages_json 无 role：按名称回退，行为与改造前一致。
func TestBuildDefaultDAGPlanFallsBackToLegacyName(t *testing.T) {
	plan := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "develop", AgentID: "agt_1"},
		{Name: "test", AgentID: "agt_2"},
	})
	if plan.Nodes[0].Role != domwf.RoleDevelop || plan.Nodes[1].Role != domwf.RoleTest {
		t.Fatalf("legacy fallback broken: %+v", []string{plan.Nodes[0].Role, plan.Nodes[1].Role})
	}
}

// Human Gate 以 requires_approval 为准：改名后的审批阶段不再生成 WorkItem。
func TestBuildDefaultDAGPlanSkipsGateByFlag(t *testing.T) {
	plan := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "research", StageRole: domwf.RoleResearch, AgentID: "agt_1"},
		{Name: "合规复核", RequiresApproval: true},
	})
	if len(plan.Nodes) != 1 {
		t.Fatalf("gate must not become a work item, got %d nodes", len(plan.Nodes))
	}
	if plan.Nodes[0].Stage != "research" {
		t.Fatalf("unexpected node: %+v", plan.Nodes[0])
	}
}
