// RP-3 through the arch-test path: TestArchitecture fails on checks.ArchTestFailures, which
// applies arch_exceptions as the CLI (RunAll) does, so a FAIL-level exception passes both.
package selftest

import (
	"testing"

	"example.com/app/tools/archcheck/checks"
)

// twoFreeFunctions plants one CA-06 violation in a value-constructor file and one elsewhere.
func twoFreeFunctions(t *testing.T) string {
	t.Helper()
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{
		"internal/domain/value_constructors.go": "package domain\n\nfunc String(v string) Ok { return Ok{X: len(v)} }\n",
		"internal/usecases/stray.go":            "package usecases\n\nfunc stray() int { return 1 }\n",
	})
	return root
}

func archTestFailures(t *testing.T, root string, exceptions []checks.ArchException) []checks.Finding {
	t.Helper()
	cfg := fixtureConfig()
	cfg.ArchExceptions = exceptions
	c, err := checks.NewCtx(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return checks.ArchTestFailures(c, checks.MechanicalChecks["CA-06"])
}

func TestRP3ArchTestHidesOnlyTheListedRuleAndPath(t *testing.T) {
	root := twoFreeFunctions(t)
	if fails := archTestFailures(t, root, nil); len(fails) != 2 {
		t.Fatalf("without exceptions expected both CA-06 findings, got %v", findingTuples(fails))
	}
	listed := []checks.ArchException{
		{Rule: "CA-06", Path: "domain/value_constructors.go", Reason: "typed field constructors", Owner: "selftest"},
	}
	fails := archTestFailures(t, root, listed)
	if len(fails) != 1 || fails[0].Path != "internal/usecases/stray.go" {
		t.Errorf("expected only the unlisted stray.go CA-06, got %v", findingTuples(fails))
	}
}

func TestRP3ArchTestExceptionForAnotherRuleHidesNothing(t *testing.T) {
	otherRule := []checks.ArchException{
		{Rule: "CA-05", Path: "domain/value_constructors.go", Reason: "wrong rule", Owner: "selftest"},
	}
	if fails := archTestFailures(t, twoFreeFunctions(t), otherRule); len(fails) != 2 {
		t.Errorf("a CA-05 exception must not hide CA-06, got %v", findingTuples(fails))
	}
}

func staleExceptions(t *testing.T, root string, exceptions []checks.ArchException) []checks.Finding {
	t.Helper()
	cfg := fixtureConfig()
	cfg.ArchExceptions = exceptions
	c, err := checks.NewCtx(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return checks.StaleExceptions(c)
}

func TestRP3StaleExceptionsReportsOnlyUnmatchedEntries(t *testing.T) {
	root := twoFreeFunctions(t)
	if got := staleExceptions(t, root, nil); len(got) != 0 {
		t.Errorf("no exceptions must report nothing, got %v", findingTuples(got))
	}
	matching := checks.ArchException{Rule: "CA-06", Path: "domain/value_constructors.go", Reason: "r", Owner: "selftest"}
	if got := staleExceptions(t, root, []checks.ArchException{matching}); len(got) != 0 {
		t.Errorf("a matching exception is not stale, got %v", findingTuples(got))
	}
	noPath := checks.ArchException{Rule: "CA-06", Path: "domain/no_such_file.go", Reason: "r", Owner: "selftest"}
	got := staleExceptions(t, root, []checks.ArchException{noPath})
	if len(got) != 1 || got[0].RuleID != "RP-3" || got[0].Path != "domain/no_such_file.go" {
		t.Errorf("path matching nothing must be stale, got %v", findingTuples(got))
	}
	wrongRule := checks.ArchException{Rule: "CA-05", Path: "domain/value_constructors.go", Reason: "r", Owner: "selftest"}
	got = staleExceptions(t, root, []checks.ArchException{wrongRule})
	if len(got) != 1 || got[0].RuleID != "RP-3" {
		t.Errorf("right path but rule with no finding there must be stale, got %v", findingTuples(got))
	}
}
