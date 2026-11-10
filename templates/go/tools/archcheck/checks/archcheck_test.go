package checks

import (
	"path/filepath"
	"testing"
)

// TestArchitecture is the project's own arch test (SKILL.md §Checks / lang/go.md §Arch test
// command): `go test ./... -run 'TestArchitecture/CA-06'` runs exactly one rule's mechanical
// check against templates/go itself (repoRoot three levels up from tools/archcheck/checks).
// archcheck.json's arch_exceptions apply as in the CLI; REVIEW findings never fail here.
func TestArchitecture(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join(".", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ProjectConfig(repoRoot) // DefaultConfig + templates/go/archcheck.json (CA-23 table)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Placements) == 0 {
		t.Fatal("templates/go/archcheck.json must ship the CA-23 placement table")
	}
	c, err := NewCtx(repoRoot, cfg)
	if err != nil {
		t.Fatalf("NewCtx: %v", err)
	}
	if !c.HasAnyRing() {
		t.Fatal("templates/go must be layered (HasAnyRing == true) to run the mechanical checks")
	}
	for id, fn := range MechanicalChecks {
		t.Run(id, func(t *testing.T) {
			for _, f := range ArchTestFailures(c, fn) {
				t.Errorf("%s %s:%d — %s (fix: %s)", f.RuleID, f.Path, f.Line, f.What, f.Fix)
			}
		})
	}
	t.Run("RP-1", func(t *testing.T) {
		for _, f := range CheckRP1RingRegistry(c) {
			t.Errorf("%s %s:%d — %s", f.RuleID, f.Path, f.Line, f.What)
		}
	})
	t.Run("RP-3", func(t *testing.T) {
		for _, f := range StaleExceptions(c) {
			t.Errorf("%s %s — %s (fix: %s)", f.RuleID, f.Path, f.What, f.Fix)
		}
	})
	t.Run("RP-5", func(t *testing.T) {
		for _, f := range CheckRP5WiringModule(c) {
			t.Errorf("%s %s:%d — %s", f.RuleID, f.Path, f.Line, f.What)
		}
	})
}
