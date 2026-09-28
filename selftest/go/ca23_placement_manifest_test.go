package selftest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/app/tools/archcheck/checks"
)

// ca23Config is fixtureConfig plus the fixtures' placement table, loaded through the same JSON
// tags `--config` uses.
func ca23Config(t *testing.T) checks.Config {
	t.Helper()
	cfg := fixtureConfig()
	data, err := os.ReadFile(filepath.Join(fixturesDir, "ca23_placements.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Placements) == 0 {
		t.Fatal("ca23_placements.json decoded to zero placements")
	}
	return cfg
}

// expectOnlyCA23 asserts the run produced exactly one finding, a CA-23 whose Fix starts with fix.
func expectOnlyCA23(t *testing.T, found []checks.Finding, fix string) checks.Finding {
	t.Helper()
	if len(found) != 1 || found[0].RuleID != "CA-23" || !strings.HasPrefix(found[0].Fix, fix) {
		t.Fatalf("expected exactly one CA-23 finding with fix %q, got %d:", fix, len(found))
	}
	return found[0]
}

func logFindings(t *testing.T, found []checks.Finding) {
	for _, f := range found {
		t.Logf("  %s %s:%d — %s", f.RuleID, f.Path, f.Line, f.What)
	}
}

func TestCA23CleanFixtureIsGreenWhenAdopted(t *testing.T) {
	cfg := ca23Config(t)
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "clean_ok"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	found, na := checks.RunAll(c, cfg)
	logFindings(t, found)
	if len(found) != 0 {
		t.Errorf("expected zero findings, got %d", len(found))
	}
	for _, id := range na {
		if id == "CA-23" {
			t.Error("CA-23 reported N/A although placements are set")
		}
	}
}

func TestCA23aFileMatchingNoPlacement(t *testing.T) {
	found := runAllWith(t, filepath.Join(fixturesDir, "ca23_unplaced_file"), ca23Config(t))
	logFindings(t, found)
	f := expectOnlyCA23(t, found, "no placement matches")
	if f.Path != "internal/usecases/ports/sub/helper.go" {
		t.Errorf("finding path = %s", f.Path)
	}
}

func TestCA23bExportedTypeNotMatchingItsPlacement(t *testing.T) {
	found := runAllWith(t, filepath.Join(fixturesDir, "ca23_misnamed_type"), ca23Config(t))
	logFindings(t, found)
	f := expectOnlyCA23(t, found, "rename it or move it")
	if f.Symbol != "CacheStore" {
		t.Errorf("finding symbol = %s", f.Symbol)
	}
}

func TestCA23cBannedSuffixOnUnexportedType(t *testing.T) {
	found := runAllWith(t, filepath.Join(fixturesDir, "ca23_banned_suffix"), ca23Config(t))
	logFindings(t, found)
	f := expectOnlyCA23(t, found, "a loop that fires a use case")
	if f.Symbol != "pollScheduler" {
		t.Errorf("finding symbol = %s", f.Symbol)
	}
}

func TestCA23dPlacementMatchingNoFile(t *testing.T) {
	cfg := ca23Config(t)
	cfg.Placements = append(cfg.Placements, checks.Placement{Glob: "interfaces/timers/*.go", Role: "timer"})
	found := runAllWith(t, filepath.Join(fixturesDir, "clean_ok"), cfg)
	logFindings(t, found)
	f := expectOnlyCA23(t, found, "delete the dead placement")
	if !strings.Contains(f.What, "interfaces/timers/*.go") {
		t.Errorf("finding what = %s", f.What)
	}
}

func TestCA23NotAdoptedIsNA(t *testing.T) {
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "ca23_banned_suffix"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	found, na := checks.RunAll(c, cfg)
	if len(found) != 0 {
		t.Errorf("expected zero findings with no placements, got %d", len(found))
	}
	hasNA := false
	for _, id := range na {
		hasNA = hasNA || id == "CA-23"
	}
	if !hasNA {
		t.Errorf("expected CA-23 among N/A rules, got %v", na)
	}
}

func TestCA23KitDefaultIsNotAdopted(t *testing.T) {
	// A foreign-repo audit with no archcheck.json must report N/A, never flood (a).
	if n := len(checks.DefaultConfig().Placements); n != 0 {
		t.Fatalf("DefaultConfig().Placements must be empty, has %d rows", n)
	}
}

func TestCA23CLIReportsNotAdopted(t *testing.T) {
	// No --config and no archcheck.json in the fixture: kit defaults, CA-23 N/A.
	stdout, code := runCLI(t, "--root", filepath.Join(fixturesDir, "clean_ok"))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stdout=%s", code, stdout)
	}
	if !strings.Contains(stdout, "N/A   CA-23  not adopted by this project") {
		t.Errorf("stdout must report CA-23 N/A, got: %s", stdout)
	}
}

func TestCLIAutoLoadsTheTemplateProjectConfig(t *testing.T) {
	stdout, code := runCLI(t, "--root", filepath.Join(here(), "..", "..", "templates", "go"))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stdout=%s", code, stdout)
	}
	if strings.Contains(stdout, "CA-23") {
		t.Errorf("template run must have CA-23 adopted (archcheck.json auto-loaded), got: %s", stdout)
	}
}

func TestCA23GlobMatch(t *testing.T) {
	cases := []struct {
		glob, rel string
		want      bool
	}{
		{"usecases/*.go", "usecases/ok.go", true},
		{"usecases/*.go", "usecases/ports/ok.go", false}, // `*` never crosses `/`
		{"usecases/*/*.go", "usecases/ports/ok.go", true},
		{"interfaces/**/*.go", "interfaces/ok.go", true}, // `**` spans zero segments
		{"interfaces/**/*.go", "interfaces/http/handlers/ok.go", true},
		{"interfaces/**/*.go", "infrastructure/ok.go", false},
		{"bootstrap/wire.go", "bootstrap/wire.go", true},
		{"bootstrap/wire.go", "bootstrap/server.go", false},
	}
	for _, tc := range cases {
		if got := checks.GlobMatch(tc.glob, tc.rel); got != tc.want {
			t.Errorf("GlobMatch(%q, %q) = %v, want %v", tc.glob, tc.rel, got, tc.want)
		}
	}
}

// templateCopyWith copies the Go template's source tree (go.mod, archcheck.json, cmd/, internal/)
// into a temp dir and plants one extra file at internal/<rel>, so a CA-23 test runs under the
// template's OWN ProjectConfig rather than the fixture table.
func templateCopyWith(t *testing.T, rel, src string) string {
	t.Helper()
	template := filepath.Join(here(), "..", "..", "templates", "go")
	dst := t.TempDir()
	for _, top := range []string{"go.mod", "archcheck.json", "cmd", "internal"} {
		root := filepath.Join(template, top)
		err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			r, _ := filepath.Rel(template, p)
			if d.IsDir() {
				return os.MkdirAll(filepath.Join(dst, r), 0o755)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(dst, r), data, 0o644)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	planted := filepath.Join(dst, "internal", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(planted), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(planted, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func runTemplateProjectConfig(t *testing.T, root string) []checks.Finding {
	t.Helper()
	cfg, err := checks.ProjectConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	return runAllWith(t, root, cfg)
}

// The interactor/policy split (lang/go.md §CA-23): usecases/<feature>/*.go takes verb-first
// interactor names, usecases/<feature>/policies/*.go takes role-noun policy names, each a closed
// allow-list. A type on the wrong side of the split is a CA-23 finding under the template table.
func TestCA23TemplatePolicyNamedTypeInInteractorDirFails(t *testing.T) {
	root := templateCopyWith(t, "usecases/greetings/farewell_renderer.go",
		"package greetings\n\n// FarewellRenderer is a policy planted beside the interactors.\ntype FarewellRenderer struct{}\n")
	found := runTemplateProjectConfig(t, root)
	logFindings(t, found)
	f := expectOnlyCA23(t, found, "rename it or move it")
	if f.Symbol != "FarewellRenderer" {
		t.Errorf("finding symbol = %s", f.Symbol)
	}
}

func TestCA23TemplateInteractorNamedTypeInPoliciesDirFails(t *testing.T) {
	root := templateCopyWith(t, "usecases/greetings/policies/create_farewell.go",
		"package policies\n\n// CreateFarewell is an interactor planted among the policies.\ntype CreateFarewell struct{}\n")
	found := runTemplateProjectConfig(t, root)
	logFindings(t, found)
	f := expectOnlyCA23(t, found, "rename it or move it")
	if f.Symbol != "CreateFarewell" {
		t.Errorf("finding symbol = %s", f.Symbol)
	}
}

func TestCA23TemplateUnlistedVerbAndNounFail(t *testing.T) {
	// Closed allow-lists: a verb or role noun the template does not ship is added in review, not
	// accepted by a catch-all.
	for rel, typ := range map[string]string{
		"usecases/greetings/delete_greeting.go":             "package greetings\n\ntype DeleteGreeting struct{}\n",
		"usecases/greetings/policies/greeting_validator.go": "package policies\n\ntype GreetingValidator struct{}\n",
	} {
		t.Run(rel, func(t *testing.T) {
			found := runTemplateProjectConfig(t, templateCopyWith(t, rel, typ))
			logFindings(t, found)
			expectOnlyCA23(t, found, "rename it or move it")
		})
	}
}
