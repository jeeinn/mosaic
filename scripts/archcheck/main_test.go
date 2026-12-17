package main

import (
	"strings"
	"testing"
)

func TestCheckImportsClean(t *testing.T) {
	violations := CheckImports(map[string][]string{
		"mosaic/domain/shared":      {"context", "crypto/sha256", "encoding/json"},
		"mosaic/domain/tenancy":     {"context", "mosaic/domain/shared"},
		"mosaic/application/ports":  {"context", "time"},
		"mosaic/application/system": {"context", "mosaic/application/ports", "mosaic/domain/tenancy"},
	})
	if len(violations) != 0 {
		t.Fatalf("expected 0 violations, got %v", violations)
	}
}

func TestCheckImportsRejectsProviderAndInfraDepsInApplication(t *testing.T) {
	violations := CheckImports(map[string][]string{
		"mosaic/application/orchestrator": {"mosaic/providers/vcs", "os/exec", "path/filepath", "os"},
		// providers/ itself may import domain and stdlib infra — only application/ is restricted.
		"mosaic/domain/vcs": {"context"},
	})
	if len(violations) != 3 {
		t.Fatalf("expected 3 violations, got %d: %v", len(violations), violations)
	}
	joined := strings.Join(violations, "\n")
	for _, want := range []string{"mosaic/providers/vcs", "os/exec", "path/filepath"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected violation mentioning %q, got:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, `"os"`) {
		t.Errorf("os must stay allowed for env reads, got:\n%s", joined)
	}
}

func TestCheckImportsRejectsFrameworkAndUpwardDeps(t *testing.T) {
	violations := CheckImports(map[string][]string{
		"mosaic/domain/mission":     {"go.laravel.com/db", "mosaic/application/ports"},
		"mosaic/application/system": {"go.laravel.com/web", "mosaic/adapters/orm", "net/http", "database/sql"},
	})
	if len(violations) != 6 {
		t.Fatalf("expected 6 violations, got %d: %v", len(violations), violations)
	}
	joined := strings.Join(violations, "\n")
	for _, want := range []string{"go.laravel.com/db", "mosaic/application/ports", "go.laravel.com/web", "mosaic/adapters/orm", "net/http", "database/sql"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected violation mentioning %q, got:\n%s", want, joined)
		}
	}
}
