package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	domrt "mosaic/domain/runtime"
	"mosaic/domain/shared"
	"mosaic/domain/tenancy"
)

const (
	defaultSandboxTimeout = 15 * time.Second
	maxSandboxTimeout     = 60 * time.Second
	maxSandboxOutputBytes = 32 * 1024
)

// SandboxTestRunTool runs whitelisted test commands inside an isolated directory
// without invoking a shell, with strict timeout and env scrubbing (V1.2-T4 Option B).
type SandboxTestRunTool struct {
	WorkDir string
	Timeout time.Duration
}

func (t SandboxTestRunTool) Spec() domrt.ToolSpec {
	to := t.Timeout
	if to <= 0 || to > maxSandboxTimeout {
		to = defaultSandboxTimeout
	}
	return domrt.ToolSpec{
		Name:               "sandbox.test.run",
		Description:        "Run a whitelisted test command (go test/vet, npm test, pytest) inside the isolated sandbox directory.",
		RequiredFields:     []string{"command"},
		RequiredPermission: "sandbox.test.run",
		Timeout:            to,
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command": map[string]any{"type": "string", "description": "Whitelisted binary: go, npm, or pytest"},
				"args":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"subdir":  map[string]any{"type": "string", "description": "Optional relative subdirectory inside sandbox"},
			},
			"required": []string{"command"},
		},
	}
}

func isAllowedSandboxCommand(bin string, args []string) bool {
	switch bin {
	case "go":
		return len(args) >= 1 && (args[0] == "test" || args[0] == "vet")
	case "npm":
		return len(args) >= 1 && args[0] == "test"
	case "pytest":
		return true
	default:
		return false
	}
}

func scrubbedEnv() []string {
	blockedPrefixes := []string{"MOSAIC_", "OPENAI_", "ANTHROPIC_", "AWS_", "GITHUB_", "STRIPE_", "SECRET", "API_KEY", "TOKEN"}
	out := make([]string, 0, 16)
	for _, kv := range os.Environ() {
		upper := strings.ToUpper(kv)
		blocked := false
		for _, p := range blockedPrefixes {
			if strings.HasPrefix(upper, p) || strings.Contains(strings.SplitN(upper, "=", 2)[0], p) {
				blocked = true
				break
			}
		}
		if !blocked {
			out = append(out, kv)
		}
	}
	return out
}

func (t SandboxTestRunTool) Execute(ctx context.Context, tc tenancy.TenantContext, args map[string]any) (string, error) {
	if strings.TrimSpace(tc.OrganizationID) == "" {
		return "", shared.ErrForbidden
	}
	if strings.TrimSpace(t.WorkDir) == "" {
		return "", fmt.Errorf("%w: sandbox workdir is not configured", shared.ErrInvalidArgument)
	}
	bin, _ := args["command"].(string)
	bin = strings.TrimSpace(bin)
	var cmdArgs []string
	if rawArgs, ok := args["args"].([]any); ok {
		for _, a := range rawArgs {
			if s, ok := a.(string); ok {
				cmdArgs = append(cmdArgs, s)
			}
		}
	} else if strArgs, ok := args["args"].([]string); ok {
		cmdArgs = strArgs
	}
	if !isAllowedSandboxCommand(bin, cmdArgs) {
		return "", fmt.Errorf("%w: command %q with args %v is not in sandbox whitelist", shared.ErrForbidden, bin, cmdArgs)
	}

	baseAbs, err := filepath.Abs(t.WorkDir)
	if err != nil {
		return "", err
	}
	runDir := baseAbs
	if sub, _ := args["subdir"].(string); strings.TrimSpace(sub) != "" {
		if filepath.IsAbs(sub) || strings.Contains(sub, "..") || strings.Contains(sub, `\`) {
			return "", fmt.Errorf("%w: invalid sandbox subdir", shared.ErrForbidden)
		}
		candidate := filepath.Join(baseAbs, filepath.Clean(sub))
		rel, err := filepath.Rel(baseAbs, candidate)
		if err != nil || strings.HasPrefix(rel, "..") {
			return "", fmt.Errorf("%w: sandbox subdir escapes root", shared.ErrForbidden)
		}
		runDir = candidate
	}

	to := t.Timeout
	if to <= 0 || to > maxSandboxTimeout {
		to = defaultSandboxTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, to)
	defer cancel()

	cmd := exec.CommandContext(runCtx, bin, cmdArgs...)
	cmd.Dir = runDir
	cmd.Env = scrubbedEnv()

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	err = cmd.Run()
	timedOut := errors.Is(runCtx.Err(), context.DeadlineExceeded)
	exitCode := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else if timedOut {
			exitCode = -1
		} else {
			return "", err
		}
	}

	outStr := buf.String()
	truncated := false
	if len(outStr) > maxSandboxOutputBytes {
		outStr = outStr[:maxSandboxOutputBytes] + "\n...[truncated]"
		truncated = true
	}

	payload, _ := json.Marshal(map[string]any{
		"command":   bin,
		"args":      cmdArgs,
		"exit_code": exitCode,
		"timed_out": timedOut,
		"truncated": truncated,
		"output":    outStr,
	})
	if timedOut {
		return string(payload), fmt.Errorf("sandbox command timed out after %s", to)
	}
	return string(payload), nil
}
