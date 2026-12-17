package agent_test

import (
	"reflect"
	"testing"

	domagt "mosaic/domain/agent"
)

func TestPresetDefaultsGatewaySafe(t *testing.T) {
	p := domagt.PresetDefaults()
	// Development preset previously died on "max tool calls exceeded: limit 16"
	// with real gateways; the baseline must leave room for multi-role tool loops.
	if p.MaxDurationSec < 300 {
		t.Fatalf("preset MaxDurationSec=%d, want >=300 (real gateway headroom)", p.MaxDurationSec)
	}
	if p.MaxTokens < 64000 {
		t.Fatalf("preset MaxTokens=%d, want >=64000", p.MaxTokens)
	}
	if p.MaxIterations < 24 {
		t.Fatalf("preset MaxIterations=%d, want >=24 for tool loops", p.MaxIterations)
	}
	if p.MaxToolCalls < 32 {
		t.Fatalf("preset MaxToolCalls=%d, want >=32", p.MaxToolCalls)
	}
}

func TestPresetPoliciesOverrideAndClamp(t *testing.T) {
	tools := []string{"project.read"}
	def := domagt.PresetDefaults()
	base := domagt.PresetPolicies(tools, domagt.Policies{})
	if base.MaxDurationSec != def.MaxDurationSec || base.MaxTokens != def.MaxTokens ||
		base.MaxIterations != def.MaxIterations || base.MaxToolCalls != def.MaxToolCalls {
		t.Fatalf("zero override must equal baseline, got %+v", base)
	}
	if len(base.AllowedTools) != 1 || base.AllowedTools[0] != "project.read" {
		t.Fatalf("allowed tools must come from preset role, got %v", base.AllowedTools)
	}

	// The baseline is a floor: low positive overrides cannot weaken guardrails.
	low := domagt.PresetPolicies(tools, domagt.Policies{MaxDurationSec: 5, MaxTokens: 10, MaxIterations: 1, MaxToolCalls: 1})
	if !reflect.DeepEqual(low, base) {
		t.Fatalf("low positive override must be ignored (floor), got %+v want %+v", low, base)
	}

	// Negative values also fall back to the baseline.
	neg := domagt.PresetPolicies(tools, domagt.Policies{MaxDurationSec: -1, MaxTokens: -5, MaxIterations: -2, MaxToolCalls: -3})
	if !reflect.DeepEqual(neg, base) {
		t.Fatalf("negative override must fall back to baseline, got %+v", neg)
	}

	// Raising within ceilings is honoured; above-ceiling values are clamped.
	up := domagt.PresetPolicies(tools, domagt.Policies{MaxDurationSec: 480, MaxTokens: 99999, MaxIterations: 28, MaxToolCalls: 999})
	if up.MaxDurationSec != 480 || up.MaxTokens != 64000 || up.MaxIterations != 28 || up.MaxToolCalls != 32 {
		t.Fatalf("raise/clamp not applied: %+v", up)
	}

	// Client cannot escalate beyond server hard ceilings.
	capped := domagt.PresetPolicies(tools, domagt.Policies{MaxDurationSec: 99999, MaxTokens: 99999, MaxIterations: 999, MaxToolCalls: 999})
	if capped.MaxDurationSec != 600 || capped.MaxTokens != 64000 || capped.MaxIterations != 32 || capped.MaxToolCalls != 32 {
		t.Fatalf("ceilings not enforced: %+v", capped)
	}

	// Client-supplied tools are ignored (must come from preset role only).
	withEvilTools := domagt.PresetPolicies(tools, domagt.Policies{AllowedTools: []string{"http.get"}})
	if len(withEvilTools.AllowedTools) != 1 || withEvilTools.AllowedTools[0] != "project.read" {
		t.Fatalf("client tools must be ignored, got %v", withEvilTools.AllowedTools)
	}
}
