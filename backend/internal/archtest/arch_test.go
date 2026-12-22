// Package archtest enforces the dependency rules between platform, app and the
// feature modules (see backend/README.md, "Architecture"). It reads only the
// import lists of non-test files, so it runs in milliseconds and needs no
// services.
package archtest

import (
	"bufio"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Third-party packages that tie code to HTTP or to a concrete store.
var (
	libGin    = []string{"github.com/gin-gonic/gin"}
	libStores = []string{
		"github.com/jmoiron/sqlx",
		"github.com/lib/pq",
		"github.com/redis/go-redis",
		"github.com/aws/aws-sdk-go-v2",
	}
	// Platform packages that are infrastructure adapters or HTTP plumbing.
	infraPlatform = []string{"postgres", "redis", "seaweedfs", "httpx"}
)

// class describes where a package lives under backend/internal.
type class struct {
	area   string // "platform", "app", "archtest", "module" or "other"
	module string // module name when area == "module"
	layer  string // "domain", "usecase", "repository", "handler", "token" or "root"
	sub    string // for platform: first path element (postgres, httpx, ...)
}

func (c class) isModuleLayer(layers ...string) bool {
	if c.area != "module" {
		return false
	}
	for _, l := range layers {
		if c.layer == l {
			return true
		}
	}
	return false
}

// isUsecaseLike: auth/token is a use-case package with its own name.
func (c class) isUsecaseLike() bool { return c.isModuleLayer("usecase", "token") }

// classify maps a slash-separated package directory relative to
// backend/internal (e.g. "modules/user/domain") to its class.
func classify(rel string) class {
	parts := strings.Split(rel, "/")
	switch parts[0] {
	case "platform":
		c := class{area: "platform"}
		if len(parts) > 1 {
			c.sub = parts[1]
		}
		return c
	case "app":
		return class{area: "app"}
	case "archtest":
		return class{area: "archtest"}
	case "modules":
		if len(parts) < 2 {
			return class{area: "other"}
		}
		c := class{area: "module", module: parts[1], layer: "root"}
		if len(parts) > 2 {
			c.layer = parts[2]
		}
		return c
	}
	return class{area: "other"}
}

// rule is one dependency constraint. check returns a non-empty reason when
// the import imp (with target class to; to.area == "" for packages outside
// backend/internal) is forbidden for a file of class from.
type rule struct {
	name  string
	check func(from class, imp string, to class) string
}

func hasPathPrefix(imp string, prefixes []string) bool {
	for _, p := range prefixes {
		if imp == p || strings.HasPrefix(imp, p+"/") {
			return true
		}
	}
	return false
}

func isInfraPlatform(to class) bool {
	if to.area != "platform" {
		return false
	}
	for _, s := range infraPlatform {
		if to.sub == s {
			return true
		}
	}
	return false
}

var rules = []rule{
	{"1: platform must not depend on modules or app", func(from class, _ string, to class) string {
		if from.area == "platform" && (to.area == "module" || to.area == "app") {
			return "platform imports " + to.area
		}
		return ""
	}},
	{"2: domain is pure", func(from class, imp string, to class) string {
		if !from.isModuleLayer("domain") {
			return ""
		}
		switch {
		case hasPathPrefix(imp, libGin), hasPathPrefix(imp, libStores):
			return "domain imports an HTTP/storage library"
		case to.isUsecaseLike(), to.isModuleLayer("repository", "handler"):
			return "domain imports a " + to.layer + " package"
		case isInfraPlatform(to):
			return "domain imports platform/" + to.sub
		}
		return ""
	}},
	{"3: usecase depends only on domain and pure platform", func(from class, imp string, to class) string {
		if !from.isUsecaseLike() {
			return ""
		}
		switch {
		case hasPathPrefix(imp, libGin), hasPathPrefix(imp, libStores):
			return "usecase imports an HTTP/storage library"
		case to.isModuleLayer("repository", "handler"):
			return "usecase imports a " + to.layer + " package"
		case isInfraPlatform(to):
			return "usecase imports platform/" + to.sub
		}
		return ""
	}},
	{"4: repository knows nothing about HTTP or use cases", func(from class, imp string, to class) string {
		if !from.isModuleLayer("repository") {
			return ""
		}
		switch {
		case hasPathPrefix(imp, libGin):
			return "repository imports gin"
		case to.isUsecaseLike(), to.isModuleLayer("handler"):
			return "repository imports a " + to.layer + " package"
		}
		return ""
	}},
	{"5: handler talks to use cases, never to storage", func(from class, imp string, to class) string {
		if !from.isModuleLayer("handler") {
			return ""
		}
		switch {
		case to.isModuleLayer("repository"):
			return "handler imports a repository package"
		case hasPathPrefix(imp, libStores):
			return "handler imports a storage library"
		}
		return ""
	}},
	{"6: another module is reachable only through its domain", func(from class, _ string, to class) string {
		if from.area == "module" && to.area == "module" && from.module != to.module && to.layer != "domain" {
			return fmt.Sprintf("module %s imports %s/%s", from.module, to.module, to.layer)
		}
		return ""
	}},
	{"7: module roots are wired only by app (and cmd)", func(from class, _ string, to class) string {
		if to.isModuleLayer("root") && from.area != "app" {
			return "imports the root package of module " + to.module
		}
		return ""
	}},
}

// exceptions lists deliberate, reviewed violations as "file|import" (file
// relative to backend/internal). Keep it empty; add an entry only with a
// comment explaining why the rule cannot hold for that import.
var exceptions = map[string]string{}

type violation struct{ file, imp, rule, reason string }

func (v violation) String() string {
	return fmt.Sprintf("%s: forbidden import %s (rule %s: %s)", v.file, v.imp, v.rule, v.reason)
}

// checkImport applies every rule to one import of one file.
func checkImport(internalPrefix, file string, from class, imp string) []violation {
	var to class
	if rest, ok := strings.CutPrefix(imp, internalPrefix); ok {
		to = classify(rest)
	}
	var out []violation
	for _, r := range rules {
		if reason := r.check(from, imp, to); reason != "" {
			if _, ok := exceptions[file+"|"+imp]; ok {
				continue
			}
			out = append(out, violation{file: file, imp: imp, rule: r.name, reason: reason})
		}
	}
	return out
}

// modulePath reads the module path from backend/go.mod.
func modulePath(t *testing.T, goMod string) string {
	t.Helper()
	f, err := os.Open(goMod)
	if err != nil {
		t.Fatalf("open go.mod: %v", err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "module "); ok {
			return strings.TrimSpace(rest)
		}
	}
	t.Fatalf("no module line in %s", goMod)
	return ""
}

func TestDependencyRules(t *testing.T) {
	internalDir, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	internalPrefix := modulePath(t, filepath.Join(internalDir, "..", "go.mod")) + "/internal/"

	fset := token.NewFileSet()
	var violations []violation
	scanned := map[string]int{}
	err = filepath.WalkDir(internalDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(internalDir, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		from := classify(filepath.ToSlash(filepath.Dir(rel)))
		scanned[from.area]++

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range f.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			violations = append(violations, checkImport(internalPrefix, rel, from, imp)...)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", internalDir, err)
	}

	// Guard against a path bug that would make the test pass on nothing.
	for _, area := range []string{"platform", "app", "module"} {
		if scanned[area] == 0 {
			t.Fatalf("scanned no %s files under %s (scanned: %v)", area, internalDir, scanned)
		}
	}

	if len(violations) > 0 {
		lines := make([]string, 0, len(violations))
		for _, v := range violations {
			lines = append(lines, v.String())
		}
		sort.Strings(lines)
		t.Errorf("%d dependency rule violation(s):\n%s", len(lines), strings.Join(lines, "\n"))
	}
}

// TestRulesSelfCheck feeds known-good and known-bad imports through the same
// code path, so the rule table cannot silently stop matching.
func TestRulesSelfCheck(t *testing.T) {
	const prefix = "example.com/backend/internal/"

	if got := classify("modules/user/domain"); got.area != "module" || got.module != "user" || got.layer != "domain" {
		t.Fatalf("classify(modules/user/domain) = %+v", got)
	}
	if got := classify("modules/auth"); got.layer != "root" {
		t.Fatalf("classify(modules/auth) = %+v, want layer root", got)
	}
	if got := classify("platform/httpx/middleware"); got.area != "platform" || got.sub != "httpx" {
		t.Fatalf("classify(platform/httpx/middleware) = %+v", got)
	}

	cases := []struct {
		name  string
		from  string // package dir relative to internal
		imp   string
		wantN int
	}{
		{"domain -> repository", "modules/user/domain", prefix + "modules/user/repository", 1},
		{"domain -> gin", "modules/user/domain", "github.com/gin-gonic/gin", 1},
		{"usecase -> platform/postgres", "modules/user/usecase", prefix + "platform/postgres", 1},
		{"token -> go-redis", "modules/auth/token", "github.com/redis/go-redis/v9", 1},
		{"repository -> handler", "modules/user/repository", prefix + "modules/user/handler", 1},
		{"handler -> sqlx", "modules/user/handler", "github.com/jmoiron/sqlx", 1},
		{"platform -> module", "platform/redis", prefix + "modules/auth/token", 1},
		{"cross-module usecase", "modules/auth/usecase", prefix + "modules/user/usecase", 1},
		{"module root from another module root", "modules/auth", prefix + "modules/user", 2},
		{"cross-module domain is fine", "modules/auth/usecase", prefix + "modules/user/domain", 0},
		{"app may import module roots", "app", prefix + "modules/user", 0},
		{"handler -> httpx is fine", "modules/user/handler", prefix + "platform/httpx", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := checkImport(prefix, tc.from+"/x.go", classify(tc.from), tc.imp)
			if len(got) != tc.wantN {
				t.Errorf("violations = %v, want %d", got, tc.wantN)
			}
		})
	}
}
