package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Forbidden import prefixes for domain/ and application/ (SSOT: ARCHITECTURE.md §3.2, AGENTS.md §3 #1).
var forbiddenPrefixesCommon = []string{
	"go.laravel.com",
	"net/http",
	"database/sql",
	"modernc.org/sqlite",
	"github.com/mattn/go-sqlite3",
	"github.com/jackc/pgx",
	"mosaic/adapters",
	"mosaic/bootstrap",
	"mosaic/routes",
	"mosaic/models",
	"mosaic/services",
}

// Forbidden for application/ only: external systems must go through domain/ Ports, and process
// execution / filesystem layout belong to adapters or providers (ARCHITECTURE.md §3.2, ADR-012).
var forbiddenPrefixesAppOnly = []string{
	"mosaic/providers",
	"os/exec",
	"path/filepath",
}

type goListPkg struct {
	ImportPath string   `json:"ImportPath"`
	Imports    []string `json:"Imports"`
}

func CheckImports(pkgImports map[string][]string) []string {
	var violations []string
	for pkg, imports := range pkgImports {
		isDomain := pkg == "mosaic/domain" || strings.HasPrefix(pkg, "mosaic/domain/")
		isApp := pkg == "mosaic/application" || strings.HasPrefix(pkg, "mosaic/application/")
		if !isDomain && !isApp {
			continue
		}
		for _, imp := range imports {
			for _, bad := range forbiddenPrefixesCommon {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					violations = append(violations, fmt.Sprintf("%s imports forbidden package %s", pkg, imp))
				}
			}
			if isDomain && (imp == "mosaic/application" || strings.HasPrefix(imp, "mosaic/application/")) {
				violations = append(violations, fmt.Sprintf("%s (domain layer) must not import application layer %s", pkg, imp))
			}
			if isApp {
				for _, bad := range forbiddenPrefixesAppOnly {
					if imp == bad || strings.HasPrefix(imp, bad+"/") {
						violations = append(violations, fmt.Sprintf("%s (application layer) must use a domain Port instead of %s", pkg, imp))
					}
				}
			}
		}
	}
	return violations
}

func main() {
	cmd := exec.Command("go", "list", "-json", "./domain/...", "./application/...")
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "archcheck: go list failed: %v\n", err)
		os.Exit(1)
	}

	pkgImports := make(map[string][]string)
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p goListPkg
		if err := dec.Decode(&p); err != nil {
			if err == io.EOF {
				break
			}
			fmt.Fprintf(os.Stderr, "archcheck: decode go list output: %v\n", err)
			os.Exit(1)
		}
		pkgImports[p.ImportPath] = p.Imports
	}

	violations := CheckImports(pkgImports)
	if len(violations) > 0 {
		fmt.Fprintln(os.Stderr, "FAIL: architecture boundary violations detected:")
		for _, v := range violations {
			fmt.Fprintf(os.Stderr, "  - %s\n", v)
		}
		os.Exit(1)
	}

	fmt.Printf("OK: checked %d packages under domain/ and application/ — zero forbidden imports.\n", len(pkgImports))
}
