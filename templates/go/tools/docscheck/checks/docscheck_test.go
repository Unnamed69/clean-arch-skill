package checks

import (
	"path/filepath"
	"testing"
)

// TestDocs is the project's own docs check (lang/go.md §Docs check): one subtest per check, run
// against the repo root three levels up from tools/docscheck/checks.
func TestDocs(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	for _, c := range Checks {
		t.Run(c.Name, func(t *testing.T) {
			for _, f := range c.Run(root, cfg) {
				t.Errorf("docs %s %s:%d — %s (fix: %s)", f.Check, f.Path, f.Line, f.What, f.Fix)
			}
		})
	}
}
