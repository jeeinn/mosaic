package llm

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	domrt "mosaic/domain/runtime"
)

func TestMockSandboxCommandFollowsCloneListing(t *testing.T) {
	cases := []struct {
		name     string
		listing  string
		wantCmd  string
		wantArgs []string
	}{
		{"go module", "README.md\ngo.mod\nok_test.go", "go", []string{"test", "./..."}},
		{"node package", "README.md\npackage.json\nsrc/index.js", "npm", []string{"test"}},
		{"python project", "README.md\npyproject.toml\napp/main.py", "pytest", []string{"-q"}},
		{"unknown falls back to go", "README.md\nmain.txt", "go", []string{"test", "./..."}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &MockProvider{}
			resp, err := mock.Generate(context.Background(), domrt.ModelRequest{
				Model: "mock-mosaic-1",
				Messages: []domrt.Message{
					{Role: domrt.RoleSystem, Content: "你是研发团队的测试工程师。"},
					{Role: domrt.RoleUser, Content: "[Development Test] add a health check\n#### repo rep_1 (primary)\n" + tc.listing + "\n"},
				},
				Tools: []domrt.ToolSpec{{Name: "sandbox.test.run"}},
			})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}
			if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "sandbox.test.run" {
				t.Fatalf("expected sandbox.test.run tool call, got %+v", resp.ToolCalls)
			}
			args := resp.ToolCalls[0].Arguments
			if got := args["command"]; got != tc.wantCmd {
				t.Fatalf("command = %v, want %s", got, tc.wantCmd)
			}
			raw, _ := args["args"].([]any)
			if len(raw) != len(tc.wantArgs) {
				t.Fatalf("args = %v, want %v", raw, tc.wantArgs)
			}
			for i := range raw {
				if raw[i] != tc.wantArgs[i] {
					t.Fatalf("args = %v, want %v", raw, tc.wantArgs)
				}
			}
		})
	}
}

func TestMockTeamAdviceIsCleanAndRoleAware(t *testing.T) {
	devReviewerPrompt := "你是研发团队的代码评审员。\n职责：对照任务目标……评审程序员的补丁和测试结果。\n要求：确认补丁仅保存在本地。"
	mock := &MockProvider{}
	resp, err := mock.Generate(context.Background(), domrt.ModelRequest{
		Model: "mock-mosaic-1",
		Messages: []domrt.Message{
			{Role: domrt.RoleSystem, Content: devReviewerPrompt},
			{Role: domrt.RoleUser, Content: "Mission Goal: add a health check\nStage: team\nTask: TEAM_MEMBER_ADVICE\n请就当前目标给出建议"},
		},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(resp.Content, "评审意见") || !strings.Contains(resp.Content, "add a health check") {
		t.Fatalf("reviewer advice should be a structured review, got %q", resp.Content)
	}
	if strings.Contains(resp.Content, "TEAM_MEMBER_ADVICE") || strings.Contains(resp.Content, "Stage:") {
		t.Fatalf("advice leaked protocol markers: %q", resp.Content)
	}

	researchAdvice, err := mock.Generate(context.Background(), domrt.ModelRequest{
		Model: "mock-mosaic-1",
		Messages: []domrt.Message{
			{Role: domrt.RoleSystem, Content: "Collect source material and quotable facts for the article. Do not invent citations."},
			{Role: domrt.RoleUser, Content: "Mission Goal: write about agents\nStage: team\nTask: TEAM_MEMBER_ADVICE\n请就当前目标给出建议"},
		},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(researchAdvice.Content, "队员建议") || strings.Contains(researchAdvice.Content, "补丁仅保存在本地") {
		t.Fatalf("generic advice should not use the development review template: %q", researchAdvice.Content)
	}
}

func TestMockTeamLeadRulingOrdersDevelopmentSteps(t *testing.T) {
	mock := &MockProvider{}
	prompt := "TEAM_LEAD_RULING\nMembers:\n- id=agt_arch responsibility=planning\n- id=agt_dev responsibility=develop\n- id=agt_test responsibility=test\n- id=agt_review responsibility=review\n"
	resp, err := mock.Generate(context.Background(), domrt.ModelRequest{
		Model: "mock-mosaic-1",
		Messages: []domrt.Message{
			{Role: domrt.RoleSystem, Content: "你是团队团长。"},
			{Role: domrt.RoleUser, Content: prompt},
		},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	var doc struct {
		Steps []struct {
			AgentID  string `json:"agent_id"`
			Decision string `json:"decision"`
		} `json:"steps"`
	}
	if err := json.Unmarshal([]byte(resp.Content), &doc); err != nil {
		t.Fatalf("ruling is not JSON: %v %q", err, resp.Content)
	}
	if len(doc.Steps) != 3 || doc.Steps[0].AgentID != "agt_dev" || doc.Steps[1].AgentID != "agt_test" || doc.Steps[2].AgentID != "agt_review" {
		t.Fatalf("ruling steps = %+v, want develop -> test -> review", doc.Steps)
	}
	for _, step := range doc.Steps {
		if strings.TrimSpace(step.Decision) == "" {
			t.Fatalf("ruling step missing decision: %+v", doc.Steps)
		}
	}
}

func TestMockResearchReportMarksPlaceholderAndUsesKeywords(t *testing.T) {
	report := buildMockResearchReport("调研 Mosaic 项目首页的信息架构与展示重点")
	if !strings.Contains(report, "内置测试模型生成的占位报告") {
		t.Fatalf("report must label itself as a placeholder: %q", report)
	}
	if !strings.Contains(report, "### 2.1 Mosaic") || !strings.Contains(report, "项目首页的信息架构与展示重点") {
		t.Fatalf("report must derive keyword subsections from the goal: %q", report)
	}
}

func TestMockTeamExecutionAndGenericGoalAreClean(t *testing.T) {
	mock := &MockProvider{}
	resp, err := mock.Generate(context.Background(), domrt.ModelRequest{
		Model: "mock-mosaic-1",
		Messages: []domrt.Message{
			{Role: domrt.RoleSystem, Content: "你是研发团队的代码评审员。"},
			{Role: domrt.RoleUser, Content: "Mission Goal: add a health check\nStage: team\nTask: TEAM_STAGE_EXECUTE\nDecision:\n采纳建议"},
		},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(resp.Content, "阶段执行结果") || strings.Contains(resp.Content, "TEAM_STAGE_EXECUTE") {
		t.Fatalf("stage execution output should be clean, got %q", resp.Content)
	}

	planning, err := mock.Generate(context.Background(), domrt.ModelRequest{
		Model: "mock-mosaic-1",
		Messages: []domrt.Message{
			{Role: domrt.RoleUser, Content: "Mission Goal: 调研向量数据库\nStage: planning\nTask: 给出计划"},
		},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(planning.Content, "调研向量数据库") || strings.Contains(planning.Content, "Stage:") {
		t.Fatalf("generic answer should summarize the goal only, got %q", planning.Content)
	}
}
