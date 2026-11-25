// Self-test for templates/go/tools/archcheck/checks (imported via the `replace` directive in
// this module's go.mod — Go forbids importing a `package main`, which is why the checks
// themselves live in a separate `checks` library package; see templates/go/tools/archcheck/main.go).
//
// Not copied into projects — this is the skill's OWN test suite proving the Go checks tool is
// correct before it ever reaches a project. Mirrors selftest/python/test_selftest.py and
// selftest/typescript/selftest.test.ts: one tiny fixture per mechanical rule + per meta-check
// lives in fixtures/<name>/internal/..., each with the shared boilerplate (every ring populated
// with an inert file, so RP-1's "ring matched no files" never fires as noise, and a wire.go
// wiring module) plus exactly one injected violation.
package selftest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"example.com/app/tools/archcheck/checks"
)

func here() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Dir(file)
}

var (
	fixturesDir  = filepath.Join(here(), "fixtures")
	archcheckDir = filepath.Join(here(), "..", "..", "templates", "go", "tools", "archcheck")
)

// fixtureConfig is the kit default (CA-23 N/A). The CA-23 fixtures load their own table
// (fixtures/ca23_placements.json).
func fixtureConfig() checks.Config {
	return checks.DefaultConfig()
}

func runAll(t *testing.T, root string) []checks.Finding {
	t.Helper()
	return runAllWith(t, root, fixtureConfig())
}

func runAllWith(t *testing.T, root string, cfg checks.Config) []checks.Finding {
	t.Helper()
	c, err := checks.NewCtx(root, cfg)
	if err != nil {
		t.Fatalf("NewCtx(%s): %v", root, err)
	}
	findings, _ := checks.RunAll(c, cfg)
	return findings
}

func ruleIDs(findings []checks.Finding) map[string]bool {
	out := map[string]bool{}
	for _, f := range findings {
		out[f.RuleID] = true
	}
	return out
}

func ruleIDSet(ids map[string]bool) []string {
	out := make([]string, 0, len(ids))
	for id := range ids {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// ---- one fixture per mechanical rule: exactly that rule id, nothing else ----

var mechanicalFixtures = map[string]string{
	"ca01_dependency_rule":          "CA-01",
	"ca02_framework_free_core":      "CA-02",
	"ca03_utils_bottom":             "CA-03",
	"ca05_new_constructs_new":       "CA-05",
	"ca06_free_function":            "CA-06",
	"ca07_repo_imports_driver":      "CA-07",
	"ca09_service_locator":          "CA-09",
	"ca10_recover_swallows_boot":    "CA-10",
	"ca11_two_result_port":          "CA-11",
	"ca12_anon_interface_fallback":  "CA-12",
	"ca13_nil_check_receiver":       "CA-13",
	"ca14_bootstrap_calls_survivor": "CA-14",
	"ca15_wiring_dials":             "CA-15",
	// A feature factory under bootstrap/factories/ is wiring split out of the builder: same ban.
	"ca15_factory_dials":        "CA-15",
	"ca16_handler_imports_port": "CA-16",
	"ca17_infinite_loop":        "CA-17",
	// A daemon that breaks on a stop flag is still a daemon (rules.md CA-17 Tripwire): the
	// earlier check exempted any loop with its own break, letting this exact shape through. The
	// violation lives two levels under usecases/ (internal/usecases/daemon/) to also prove the
	// ring scan is not limited to the usecases/ root.
	"ca17_daemon_break_on_stop_flag": "CA-17",
	"ca21_adapter_imports_policy":    "CA-21",
	// The same violation against a policy nested at usecases/<feature>/policies/ (the CA-23
	// interactor/policy split): CA-21 must not be limited to the usecases/ root or one level down.
	"ca21_adapter_imports_nested_policy": "CA-21",
	// A loose file at the infrastructure root (not providers/, repositories/, generated, or the
	// settings module) sits outside every import contract — chat-v2 hid three there.
	"ca22_loose_infrastructure_file": "CA-22",
}

func TestCA21ScopesLooseInfrastructureFiles(t *testing.T) {
	// CA-21 no longer exempts infrastructure files outside providers/ and repositories/ (the old
	// "driver" exception): a loose file importing a use-cases policy is CA-21 AND CA-22.
	found := runAll(t, filepath.Join(fixturesDir, "ca21_loose_infrastructure_file_imports_policy"))
	ids := ruleIDs(found)
	if len(ids) != 2 || !ids["CA-21"] || !ids["CA-22"] {
		t.Errorf("expected exactly CA-21 and CA-22, got %v", ruleIDSet(ids))
	}
}

func TestFixtureYieldsExactlyItsRule(t *testing.T) {
	names := make([]string, 0, len(mechanicalFixtures))
	for name := range mechanicalFixtures {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		expected := mechanicalFixtures[name]
		t.Run(name, func(t *testing.T) {
			found := runAll(t, filepath.Join(fixturesDir, name))
			ids := ruleIDs(found)
			if len(ids) != 1 || !ids[expected] {
				t.Errorf("expected only %s, got %v (%d findings)", expected, ruleIDSet(ids), len(found))
				for _, f := range found {
					t.Logf("  %s %s:%d — %s", f.RuleID, f.Path, f.Line, f.What)
				}
			}
		})
	}
}

func TestCleanFixtureYieldsNothing(t *testing.T) {
	found := runAll(t, filepath.Join(fixturesDir, "clean_ok"))
	if len(found) != 0 {
		t.Errorf("expected zero findings, got %d: %+v", len(found), found)
	}
}

func TestTemplateItselfYieldsNothing(t *testing.T) {
	// ProjectConfig picks up templates/go/archcheck.json: the template ships CA-23 adopted and green.
	templateRoot := filepath.Join(here(), "..", "..", "templates", "go")
	cfg, err := checks.ProjectConfig(templateRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Placements) == 0 {
		t.Fatal("templates/go/archcheck.json must ship the CA-23 placement table")
	}
	found := runAllWith(t, templateRoot, cfg)
	if len(found) != 0 {
		t.Errorf("expected zero findings, got %d", len(found))
		for _, f := range found {
			t.Logf("  %s %s:%d — %s", f.RuleID, f.Path, f.Line, f.What)
		}
	}
}

// ---- meta-checks ----

func TestRP1UnknownTopLevelPackage(t *testing.T) {
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "rp1_unknown_package"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	found := checks.CheckRP1RingRegistry(c)
	ids := ruleIDs(found)
	if !ids["RP-1"] || len(ids) != 1 {
		t.Fatalf("expected only RP-1, got %v", ruleIDSet(ids))
	}
	any := false
	for _, f := range found {
		if strings.Contains(f.What, "rogue") {
			any = true
		}
	}
	if !any {
		t.Errorf("expected a finding naming the 'rogue' package, got %+v", found)
	}
}

func TestRP1EmptyRing(t *testing.T) {
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "rp1_empty_ring"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	found := checks.CheckRP1RingRegistry(c)
	any := false
	for _, f := range found {
		if strings.Contains(f.What, "matched no files") {
			any = true
		}
	}
	if !any {
		t.Errorf("expected a 'matched no files' finding, got %+v", found)
	}
}

func TestRP3StaleException(t *testing.T) {
	cfg := fixtureConfig()
	cfg.ArchExceptions = []checks.ArchException{
		{Rule: "CA-05", Path: "internal/domain/nonexistent.go", Reason: "made up", Owner: "nobody"},
	}
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "clean_ok"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	found, _ := checks.RunAll(c, cfg)
	ids := ruleIDs(found)
	if !ids["RP-3"] || len(ids) != 1 {
		t.Fatalf("expected only RP-3, got %v", ruleIDSet(ids))
	}
}

func TestRP4BaselineResolvedEntryMustBeRemoved(t *testing.T) {
	root := filepath.Join(fixturesDir, "rp4_baseline")
	cfg := fixtureConfig()
	c, err := checks.NewCtx(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	found, _ := checks.RunAll(c, cfg)
	ids := ruleIDs(found)
	if !ids["RP-4"] || len(ids) != 1 {
		t.Fatalf("expected only RP-4, got %v", ruleIDSet(ids))
	}
	any := false
	for _, f := range found {
		if strings.Contains(f.What, "resolved") {
			any = true
		}
	}
	if !any {
		t.Errorf("expected a 'resolved' finding, got %+v", found)
	}
}

func TestRP4BaselineSuppressesAStillPresentViolation(t *testing.T) {
	// The other half of the ratchet: an entry that STILL matches a current finding must be
	// suppressed from the report entirely (not a FAIL, not an RP-4 either).
	root := filepath.Join(fixturesDir, "ca06_free_function")
	cfg := fixtureConfig()
	c, err := checks.NewCtx(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	findings := checks.MechanicalChecks["CA-06"](c)
	if len(findings) == 0 {
		t.Fatal("fixture must actually contain a CA-06 violation")
	}
	baselinePath := filepath.Join(t.TempDir(), "arch-baseline.txt")
	writeErr := writeFile(baselinePath, findings[0].Key()+"\n")
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	newViolations, resolved := checks.ApplyBaseline(findings, baselinePath)
	if len(newViolations) != 0 {
		t.Errorf("expected no new violations, got %+v", newViolations)
	}
	if len(resolved) != 0 {
		t.Errorf("expected no resolved findings, got %+v", resolved)
	}
}

func TestRP5MissingWiringModule(t *testing.T) {
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "rp5_missing_wiring"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	found, _ := checks.RunAll(c, cfg)
	ids := ruleIDs(found)
	if !ids["RP-5"] || len(ids) != 1 {
		t.Fatalf("expected only RP-5, got %v", ruleIDSet(ids))
	}
}

// ---- unlayered mode ----

func TestUnlayeredFixtureHasNoRingDirectories(t *testing.T) {
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "unlayered"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if c.HasAnyRing() {
		t.Error("expected HasAnyRing() == false")
	}
}

func TestUnlayeredSmellScanFindsTheSeededSmells(t *testing.T) {
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "unlayered"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	found := checks.SmellScan(c)
	ids := ruleIDs(found)
	for _, expected := range []string{"CA-05", "CA-06", "CA-08", "CA-12", "CA-17"} {
		if !ids[expected] {
			t.Errorf("missing %s; got %v", expected, ruleIDSet(ids))
		}
	}
}

func TestLayeredFixtureIsNotTreatedAsUnlayered(t *testing.T) {
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "clean_ok"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !c.HasAnyRing() {
		t.Error("expected HasAnyRing() == true")
	}
}

func TestLoneUtilsDirIsNotTreatedAsLayered(t *testing.T) {
	// Part A regression (mirrors the Python/TS kits' unlayered_lone_utils fixture): a vibe-coded
	// repo with only internal/utils/ (plus unregistered routes/, db/) must run smell-scan mode.
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "unlayered_lone_utils"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if c.HasAnyRing() {
		t.Error("expected HasAnyRing() == false")
	}
}

func TestLoneUtilsSmellScanHasNoRP1AndDedupesCA09(t *testing.T) {
	cfg := fixtureConfig()
	c, err := checks.NewCtx(filepath.Join(fixturesDir, "unlayered_lone_utils"), cfg)
	if err != nil {
		t.Fatal(err)
	}
	found := checks.SmellScan(c)
	ids := ruleIDs(found)
	if ids["RP-1"] {
		t.Error("smell scan must never run RP-1")
	}
	var ca09OnLine8 []checks.Finding
	for _, f := range found {
		if f.RuleID == "CA-09" && strings.HasSuffix(f.Path, "routes/a.go") && f.Line == 8 {
			ca09OnLine8 = append(ca09OnLine8, f)
		}
	}
	if len(ca09OnLine8) != 1 {
		t.Errorf("expected exactly 1 CA-09 finding on routes/a.go:8, got %d: %+v", len(ca09OnLine8), ca09OnLine8)
	}
}

// ---- CLI contract (subprocess, exercises flag parsing + exit codes + --format json) ----

func runCLI(t *testing.T, args ...string) (stdout string, exitCode int) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"run", "."}, args...)...)
	cmd.Dir = archcheckDir
	out, err := cmd.Output()
	stdout = string(out)
	if err == nil {
		return stdout, 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return stdout, ee.ExitCode()
	}
	t.Fatalf("go run: %v", err)
	return "", -1
}

func TestCLIExitsOneOnAViolatingFixture(t *testing.T) {
	stdout, code := runCLI(t, "--root", filepath.Join(fixturesDir, "ca06_free_function"))
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%s", code, stdout)
	}
	if !strings.Contains(stdout, "CA-06") {
		t.Errorf("stdout must mention CA-06, got: %s", stdout)
	}
}

func TestCLIExitsZeroOnTheCleanFixture(t *testing.T) {
	stdout, code := runCLI(t, "--root", filepath.Join(fixturesDir, "clean_ok"),
		"--config", filepath.Join(fixturesDir, "ca23_placements.json"))
	if code != 0 {
		t.Fatalf("exit = %d, want 0; stdout=%s", code, stdout)
	}
	if strings.Contains(stdout, "FAIL") {
		t.Errorf("stdout must not contain FAIL, got: %s", stdout)
	}
}

func TestCLIReportsUnlayeredHeaderAndJSONFormat(t *testing.T) {
	stdout, code := runCLI(t, "--root", filepath.Join(fixturesDir, "unlayered"), "--format", "json")
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stdout=%s", code, stdout)
	}
	var body struct {
		Header   string           `json:"header"`
		Findings []map[string]any `json:"findings"`
	}
	if err := json.Unmarshal([]byte(stdout), &body); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if !strings.HasPrefix(body.Header, "unlayered: smell scan") {
		t.Errorf("header = %q", body.Header)
	}
	if len(body.Findings) == 0 {
		t.Error("expected at least one finding")
	}
}

func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

// ---- github.com/google/uuid is allowed in every ring (ThirdPartyAllowEverywhere, RP-2 global,
// mirrors the Python kit's pydantic selftest and the TypeScript kit's zod selftest) ----

func TestUUIDIsAllowedInEveryRing(t *testing.T) {
	found := runAll(t, filepath.Join(fixturesDir, "everywhere_allow_ok"))
	if len(found) != 0 {
		t.Errorf("expected zero findings, got %d: %+v", len(found), found)
	}
}

func TestUUIDSurvivesAConfigThatReplacesThePerRingLists(t *testing.T) {
	root := filepath.Join(fixturesDir, "everywhere_allow_ok")
	cfg := fixtureConfig()
	cfg.ThirdPartyAllow = map[string][]checks.ThirdPartyAllowEntry{}
	c, err := checks.NewCtx(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	found, _ := checks.RunAll(c, cfg)
	if len(found) != 0 {
		t.Errorf("expected zero findings, got %d: %+v", len(found), found)
	}
}

func TestARestrictedSiblingLibraryIsStillFlagged(t *testing.T) {
	found := runAll(t, filepath.Join(fixturesDir, "everywhere_allow_restricted"))
	ids := ruleIDs(found)
	want := map[string]bool{"CA-02": true, "CA-03": true, "CA-07": true}
	for id := range want {
		if !ids[id] {
			t.Errorf("expected %s among findings, got %v", id, ruleIDSet(ids))
		}
	}
	for id := range ids {
		if !want[id] {
			t.Errorf("unexpected rule id %s, got %v", id, ruleIDSet(ids))
		}
	}
}
