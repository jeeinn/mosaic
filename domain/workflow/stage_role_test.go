package workflow

import "testing"

func TestResolveStageRolePrefersExplicitRole(t *testing.T) {
	// explicit role wins even when the name looks like another role
	if got := ResolveStageRole(RoleTest, "report"); got != RoleTest {
		t.Fatalf("explicit role must win, got %q", got)
	}
	// whitespace/case normalisation
	if got := ResolveStageRole(" TEST ", "report"); got != RoleTest {
		t.Fatalf("role must be normalised, got %q", got)
	}
}

func TestResolveStageRoleLegacyFallback(t *testing.T) {
	cases := map[string]string{
		"report":   RoleReport,
		"Writing":  RoleWriting,
		"develop":  RoleDevelop,
		"test":     RoleTest,
		"planning": RolePlanning,
		"research": RoleResearch,
		"review":   RoleReview,
		"验证":       RoleOther, // renamed stage without role cannot be inferred
		"":         RoleOther,
	}
	for name, want := range cases {
		if got := ResolveStageRole("", name); got != want {
			t.Errorf("ResolveStageRole(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestIsApprovalStageUsesFlagOverName(t *testing.T) {
	if !IsApprovalStage(StageSpec{Name: "human_approval"}) {
		t.Fatal("legacy human_approval name must still be a gate")
	}
	if !IsApprovalStage(StageSpec{Name: "合规复核", RequiresApproval: true}) {
		t.Fatal("requires_approval must make any stage a gate")
	}
	if IsApprovalStage(StageSpec{Name: "review"}) {
		t.Fatal("plain review stage must not be a gate")
	}
}

func TestIsValidStageRole(t *testing.T) {
	for _, ok := range []string{"", RolePlanning, RoleResearch, RoleReport, RoleWriting, RoleDevelop, RoleTest, RoleReview, RoleOther} {
		if !IsValidStageRole(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"execution", "sandbox", "validate"} {
		if IsValidStageRole(bad) {
			t.Errorf("%q should be rejected", bad)
		}
	}
}
