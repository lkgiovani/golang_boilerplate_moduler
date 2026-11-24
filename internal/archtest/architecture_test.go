// Package archtest keeps the dependency rules of the architecture from
// silently eroding. It only parses import declarations, so it is fast and
// needs no infrastructure.
package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const (
	modulePath  = "golang_boilerplate_module"
	internalDir = "../" // internal/, relative to this package
)

// pkg is one Go package under internal/, identified by its path relative to
// internal/ (e.g. "modules/auth/application/authusecases").
type pkg struct {
	path    string
	imports []string // every import path, as written
}

// module returns the business module a package belongs to ("" for shared code).
func moduleOf(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) >= 2 && parts[0] == "modules" {
		return parts[1]
	}
	return ""
}

func loadPackages(t *testing.T) []pkg {
	t.Helper()
	byDir := map[string]map[string]bool{}
	fset := token.NewFileSet()

	err := filepath.WalkDir(internalDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(internalDir, filepath.Dir(path))
		rel = filepath.ToSlash(rel)
		if byDir[rel] == nil {
			byDir[rel] = map[string]bool{}
		}
		for _, imp := range file.Imports {
			byDir[rel][strings.Trim(imp.Path.Value, `"`)] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}

	pkgs := make([]pkg, 0, len(byDir))
	for dir, imports := range byDir {
		p := pkg{path: dir}
		for imp := range imports {
			p.imports = append(p.imports, imp)
		}
		sort.Strings(p.imports)
		pkgs = append(pkgs, p)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].path < pkgs[j].path })
	if len(pkgs) == 0 {
		t.Fatal("no packages found under internal/")
	}
	return pkgs
}

// internalImport returns the path relative to internal/ when imp is a
// package of this project.
func internalImport(imp string) (string, bool) {
	return strings.CutPrefix(imp, modulePath+"/internal/")
}

func isStdlib(imp string) bool {
	first := strings.SplitN(imp, "/", 2)[0]
	return !strings.Contains(first, ".")
}

func isDomain(path string) bool {
	parts := strings.Split(path, "/")
	return len(parts) >= 3 && parts[0] == "modules" && strings.HasSuffix(parts[2], "domain")
}

func isApplication(path string) bool {
	parts := strings.Split(path, "/")
	return len(parts) >= 3 && parts[0] == "modules" && parts[2] == "application"
}

func isContract(path string) bool {
	parts := strings.Split(path, "/")
	return len(parts) == 3 && parts[0] == "modules" && strings.HasSuffix(parts[2], "contract")
}

// Rule 1 — the domain depends on nothing but itself, the shared domain
// kernel and the standard library.
func TestDomainIsPure(t *testing.T) {
	allowedThirdParty := map[string]bool{"github.com/google/uuid": true}

	for _, p := range loadPackages(t) {
		domainPkg := isDomain(p.path) || strings.HasPrefix(p.path, "shared/domain")
		if !domainPkg {
			continue
		}
		for _, imp := range p.imports {
			if isStdlib(imp) || allowedThirdParty[imp] {
				continue
			}
			rel, internal := internalImport(imp)
			switch {
			case !internal:
				t.Errorf("%s imports third-party %s: the domain must not depend on frameworks or drivers", p.path, imp)
			case strings.HasPrefix(rel, "shared/domain"):
			case isDomain(rel) && moduleOf(rel) == moduleOf(p.path):
			default:
				t.Errorf("%s imports %s: the domain may only depend on its own domain packages and shared/domain", p.path, rel)
			}
		}
	}
}

// Rule 2 — the application layer never reaches for infrastructure.
func TestApplicationDoesNotImportInfra(t *testing.T) {
	forbidden := []string{
		"gorm.io/", "github.com/gofiber/", "go.opentelemetry.io/", "golang.org/x/crypto",
		"github.com/golang-jwt/", "github.com/redis/", "github.com/stripe/", "go.uber.org/",
		"github.com/lib/pq",
	}

	for _, p := range loadPackages(t) {
		if !isApplication(p.path) && !strings.HasPrefix(p.path, "shared/application") {
			continue
		}
		for _, imp := range p.imports {
			if rel, internal := internalImport(imp); internal {
				if strings.Contains("/"+rel+"/", "/infra/") || rel == "config" || rel == "bootstrap" {
					t.Errorf("%s imports %s: use cases depend on ports, never on infra or config", p.path, rel)
				}
				continue
			}
			for _, prefix := range forbidden {
				if strings.HasPrefix(imp, prefix) {
					t.Errorf("%s imports %s: frameworks and drivers belong behind a port", p.path, imp)
				}
			}
		}
	}
}

// Rule 3 — a module talks to another module only through its contract.
// The single exception: payments is the set of gateway adapters of plans,
// so it implements the ports declared in the plans domain.
func TestModulesTalkOnlyThroughContracts(t *testing.T) {
	for _, p := range loadPackages(t) {
		from := moduleOf(p.path)
		if from == "" {
			continue
		}
		for _, imp := range p.imports {
			rel, internal := internalImport(imp)
			to := moduleOf(rel)
			if !internal || to == "" || to == from || isContract(rel) {
				continue
			}
			if from == "payments" && to == "plans" && isDomain(rel) {
				continue
			}
			t.Errorf("%s imports %s: other modules are reached only through their *contract package", p.path, rel)
		}
	}
}

// Rule 4 — shared code knows nothing about business modules.
func TestSharedDoesNotImportModules(t *testing.T) {
	for _, p := range loadPackages(t) {
		if !strings.HasPrefix(p.path, "shared/") && p.path != "config" {
			continue
		}
		for _, imp := range p.imports {
			if rel, internal := internalImport(imp); internal && moduleOf(rel) != "" {
				t.Errorf("%s imports %s: shared code must not depend on a module", p.path, rel)
			}
		}
	}
}

// Rule 5 — the module dependency graph has no cycles.
func TestModuleGraphIsAcyclic(t *testing.T) {
	graph := map[string]map[string]bool{}
	for _, p := range loadPackages(t) {
		from := moduleOf(p.path)
		if from == "" {
			continue
		}
		if graph[from] == nil {
			graph[from] = map[string]bool{}
		}
		for _, imp := range p.imports {
			if rel, internal := internalImport(imp); internal {
				if to := moduleOf(rel); to != "" && to != from {
					graph[from][to] = true
				}
			}
		}
	}

	const (
		unvisited = iota
		visiting
		done
	)
	state := map[string]int{}
	var visit func(module string, trail []string)
	visit = func(module string, trail []string) {
		switch state[module] {
		case visiting:
			t.Errorf("module cycle: %s -> %s", strings.Join(trail, " -> "), module)
			return
		case done:
			return
		}
		state[module] = visiting
		for next := range graph[module] {
			visit(next, append(trail, module))
		}
		state[module] = done
	}
	modules := make([]string, 0, len(graph))
	for module := range graph {
		modules = append(modules, module)
	}
	sort.Strings(modules)
	for _, module := range modules {
		visit(module, nil)
	}
}
