package orchestrator

import (
	"errors"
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
	plan, err := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "研究", StageRole: domwf.RoleResearch, AgentID: "agt_1"},
		{Name: "验证", StageRole: domwf.RoleTest, AgentID: "agt_2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Nodes) != 2 {
		t.Fatalf("nodes = %d, want 2", len(plan.Nodes))
	}
	if plan.Nodes[0].Role != domwf.RoleResearch || plan.Nodes[1].Role != domwf.RoleTest {
		t.Fatalf("roles not preserved: %+v", []string{plan.Nodes[0].Role, plan.Nodes[1].Role})
	}
	if plan.Nodes[1].Stage != "验证" {
		t.Fatalf("stage name must stay as given for display, got %q", plan.Nodes[1].Stage)
	}
	if len(plan.Nodes[1].DependsOn) != 1 || plan.Nodes[1].DependsOn[0] != plan.Nodes[0].Key {
		t.Fatalf("legacy stages must stay a chain, got %+v", plan.Nodes[1].DependsOn)
	}
}

// 旧版本 stages_json 无 role：按名称回退，行为与改造前一致。
func TestBuildDefaultDAGPlanFallsBackToLegacyName(t *testing.T) {
	plan, err := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "develop", AgentID: "agt_1"},
		{Name: "test", AgentID: "agt_2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Nodes[0].Role != domwf.RoleDevelop || plan.Nodes[1].Role != domwf.RoleTest {
		t.Fatalf("legacy fallback broken: %+v", []string{plan.Nodes[0].Role, plan.Nodes[1].Role})
	}
}

// Human Gate 以 requires_approval 为准：改名后的审批阶段不再生成 WorkItem。
func TestBuildDefaultDAGPlanSkipsGateByFlag(t *testing.T) {
	plan, err := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "research", StageRole: domwf.RoleResearch, AgentID: "agt_1"},
		{Name: "合规复核", RequiresApproval: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Nodes) != 1 {
		t.Fatalf("gate must not become a work item, got %d nodes", len(plan.Nodes))
	}
	if plan.Nodes[0].Stage != "research" {
		t.Fatalf("unexpected node: %+v", plan.Nodes[0])
	}
}

func TestBuildDefaultDAGPlanJoinsExplicitBranches(t *testing.T) {
	plan, err := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "调研甲", AgentID: "agt_1"},
		{Name: "调研乙", AgentID: "agt_2"},
		{Name: "汇总", AgentID: "agt_1", DependsOn: []string{"调研甲", "调研乙"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Nodes[0].DependsOn) != 0 || len(plan.Nodes[1].DependsOn) != 0 {
		t.Fatalf("roots must not chain: %+v %+v", plan.Nodes[0].DependsOn, plan.Nodes[1].DependsOn)
	}
	if len(plan.Nodes[2].DependsOn) != 2 {
		t.Fatalf("join deps = %+v", plan.Nodes[2].DependsOn)
	}
}

func TestBuildDefaultDAGPlanRejectsUnmatchedAgent(t *testing.T) {
	_, err := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "nobody", StageRole: domwf.RoleOther},
	})
	if err == nil {
		t.Fatal("missing agent must be an error, not a silent reassignment")
	}
}

func TestExplicitCycleIsRejectedByValidator(t *testing.T) {
	stages := []domwf.StageSpec{
		{Name: "甲", AgentID: "agt_1", DependsOn: []string{"乙"}},
		{Name: "乙", AgentID: "agt_2", DependsOn: []string{"甲"}},
	}
	plan, err := buildDefaultDAGPlan("目标", testMembers(), stages)
	if err != nil {
		t.Fatal(err)
	}
	_, err = domwf.ValidatePlan(plan, stages, map[string]bool{"agt_1": true, "agt_2": true}, 32)
	if !errors.Is(err, domwf.ErrDAGCycle) {
		t.Fatalf("err = %v, want cycle", err)
	}
}

func TestBuildDefaultDAGPlanRejectsUnknownDependency(t *testing.T) {
	_, err := buildDefaultDAGPlan("目标", testMembers(), []domwf.StageSpec{
		{Name: "调研", AgentID: "agt_1", DependsOn: []string{"不存在"}},
	})
	if err == nil {
		t.Fatal("dangling depends_on must be rejected")
	}
}
