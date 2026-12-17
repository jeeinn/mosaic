package orchestrator

import (
	"errors"
	"testing"

	domwf "mosaic/domain/workflow"
)

// 改名不影响语义：显式 stage_role 必须原样落到 PlanNode.Role。
func TestBuildDefaultDAGPlanKeepsExplicitRole(t *testing.T) {
	plan, err := buildDefaultDAGPlan("目标", []domwf.StageSpec{
		{Name: "研究", StageRole: domwf.RoleResearch, AgentID: "agent_1"},
		{Name: "验证", StageRole: domwf.RoleTest, AgentID: "agent_2"},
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

// Stage name is display-only. An empty role stays "other" even when the name looks like a role.
func TestBuildDefaultDAGPlanIgnoresNameAsRole(t *testing.T) {
	plan, err := buildDefaultDAGPlan("目标", []domwf.StageSpec{
		{Name: "develop", AgentID: "agent_1"},
		{Name: "test", AgentID: "agent_2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Nodes[0].Role != domwf.RoleOther || plan.Nodes[1].Role != domwf.RoleOther {
		t.Fatalf("stage name must not set the role: %+v", []string{plan.Nodes[0].Role, plan.Nodes[1].Role})
	}
}

// Human Gate 以 requires_approval 为准：改名后的审批阶段不再生成 WorkItem。
func TestBuildDefaultDAGPlanSkipsGateByFlag(t *testing.T) {
	plan, err := buildDefaultDAGPlan("目标", []domwf.StageSpec{
		{Name: "research", StageRole: domwf.RoleResearch, AgentID: "agent_1"},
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
	plan, err := buildDefaultDAGPlan("目标", []domwf.StageSpec{
		{Name: "调研甲", AgentID: "agent_1"},
		{Name: "调研乙", AgentID: "agent_2"},
		{Name: "汇总", AgentID: "agent_1", DependsOn: []string{"调研甲", "调研乙"}},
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

func TestBuildDefaultDAGPlanRejectsMissingAgent(t *testing.T) {
	_, err := buildDefaultDAGPlan("目标", []domwf.StageSpec{
		{Name: "nobody", StageRole: domwf.RoleOther},
	})
	if err == nil {
		t.Fatal("missing agent must be an error, not a silent reassignment")
	}
}

func TestExplicitCycleIsRejectedByValidator(t *testing.T) {
	stages := []domwf.StageSpec{
		{Name: "甲", AgentID: "agent_1", DependsOn: []string{"乙"}},
		{Name: "乙", AgentID: "agent_2", DependsOn: []string{"甲"}},
	}
	plan, err := buildDefaultDAGPlan("目标", stages)
	if err != nil {
		t.Fatal(err)
	}
	_, err = domwf.ValidatePlan(plan, stages, map[string]bool{"agent_1": true, "agent_2": true}, 32)
	if !errors.Is(err, domwf.ErrDAGCycle) {
		t.Fatalf("err = %v, want cycle", err)
	}
}

func TestBuildDefaultDAGPlanRejectsUnknownDependency(t *testing.T) {
	_, err := buildDefaultDAGPlan("目标", []domwf.StageSpec{
		{Name: "调研", AgentID: "agent_1", DependsOn: []string{"不存在"}},
	})
	if err == nil {
		t.Fatal("dangling depends_on must be rejected")
	}
}
