// CA-24 sources-are-tracked: a hand-written file matched by .gitignore fails; outside a git work
// tree the rule is N/A.
package selftest

import (
	"os/exec"
	"testing"

	"example.com/app/tools/archcheck/checks"
)

// gitRepoCopy copies clean_ok into a temp dir, runs `git init` there and writes .gitignore.
func gitRepoCopy(t *testing.T, gitignore string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := cleanCopy(t, "")
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	plant(t, root, map[string]string{".gitignore": gitignore})
	return root
}

func runAllNA(t *testing.T, root string, cfg checks.Config) ([]checks.Finding, []string) {
	t.Helper()
	c, err := checks.NewCtx(root, cfg)
	if err != nil {
		t.Fatalf("NewCtx(%s): %v", root, err)
	}
	return checks.RunAll(c, cfg)
}

func hasRule(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func TestCA24IgnoredSourceFileFails(t *testing.T) {
	root := gitRepoCopy(t, "build\n")
	plant(t, root, map[string]string{"internal/infrastructure/providers/build/build_info_provider.go": `package build

type BuildInfoProvider struct{}

func (BuildInfoProvider) Ping() {}
`})
	found := runAll(t, root)
	const path = "internal/infrastructure/providers/build/build_info_provider.go"
	want := "`" + path + "` is ignored by `.gitignore:1:build`"
	if len(found) != 1 || found[0].RuleID != "CA-24" || found[0].Path != path || found[0].What != want {
		t.Errorf("expected one CA-24 %q, got %v", want, findingTuples(found))
	}
}

func TestCA24CleanGitRepoPasses(t *testing.T) {
	root := gitRepoCopy(t, "build\n")
	found, na := runAllNA(t, root, fixtureConfig())
	if len(found) != 0 {
		t.Errorf("expected zero findings, got %v", findingTuples(found))
	}
	if hasRule(na, "CA-24") {
		t.Error("CA-24 reported N/A inside a git work tree")
	}
}

func TestCA24OutsideGitWorkTreeIsNA(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{".gitignore": "internal\n"})
	found, na := runAllNA(t, root, fixtureConfig())
	if len(found) != 0 {
		t.Errorf("expected zero findings, got %v", findingTuples(found))
	}
	if !hasRule(na, "CA-24") {
		t.Errorf("expected CA-24 among N/A rules, got %v", na)
	}
}

func TestCA24ReincludePatternIsNotAHit(t *testing.T) {
	root := gitRepoCopy(t, "*.go\n!internal/**/*.go\n!cmd/**/*.go\n")
	found, na := runAllNA(t, root, fixtureConfig())
	if len(found) != 0 {
		t.Errorf("expected zero findings, got %v", findingTuples(found))
	}
	if hasRule(na, "CA-24") {
		t.Error("CA-24 reported N/A inside a git work tree")
	}
}
