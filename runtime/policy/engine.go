package policy

import (
	"errors"
	"fmt"
	"slices"

	"mosaic/domain/agent"
	domrt "mosaic/domain/runtime"
)

var (
	ErrToolNotAllowed    = errors.New("policy: tool not permitted for this agent")
	ErrApprovalRequired  = errors.New("policy: tool requires human approval")
	ErrInvalidToolParams = errors.New("policy: missing required tool argument")
)

// Engine enforces backend zero-trust tool permissions regardless of model prompt output (AC-02).
type Engine struct{}

func NewEngine() *Engine {
	return &Engine{}
}

func (e *Engine) Authorize(policies agent.Policies, spec domrt.ToolSpec, args map[string]any) error {
	if !isToolAllowed(policies.AllowedTools, spec.Name, spec.RequiredPermission) {
		return fmt.Errorf("%w: %s", ErrToolNotAllowed, spec.Name)
	}
	if spec.RequiresApproval {
		return fmt.Errorf("%w: %s", ErrApprovalRequired, spec.Name)
	}
	for _, reqField := range spec.RequiredFields {
		v, ok := args[reqField]
		if !ok || v == nil {
			return fmt.Errorf("%w: %s.%s", ErrInvalidToolParams, spec.Name, reqField)
		}
		if s, isStr := v.(string); isStr && s == "" {
			return fmt.Errorf("%w: %s.%s", ErrInvalidToolParams, spec.Name, reqField)
		}
	}
	return nil
}

func isToolAllowed(allowed []string, toolName, requiredPerm string) bool {
	if slices.Contains(allowed, toolName) {
		return true
	}
	if requiredPerm != "" && slices.Contains(allowed, requiredPerm) {
		return true
	}
	return false
}
