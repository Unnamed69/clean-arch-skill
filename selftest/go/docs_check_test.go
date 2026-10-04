// Docs check (no CA id): templates/go/tools/docscheck/checks. The clean fixture is the template's
// own knowledge base (templates/go/{AGENTS.md, CLAUDE.md, ARCHITECTURE.md, docs/}); every failure
// mode runs on a temp copy of it with one planted change. Mirrors selftest/python/test_docs_check.py
// and selftest/typescript/docs-check.test.ts.
package selftest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	docscheck "example.com/app/tools/docscheck/checks"
)

var (
	goTemplate     = filepath.Join(here(), "..", "..", "templates", "go")
	knowledgeBase  = []string{"AGENTS.md", "CLAUDE.md", "ARCHITECTURE.md", "docs"}
	docsNotesLines = []string{
		"# Notes",
		"[ok](index.md) [anchor](#x) [url](https://example.com) [mail](mailto:a@b.c) [dir](../generated/)",
		"`[code](missing-in-code.md)` and ``a ` [x](missing-in-double.md) ``",
		"```md",
		"[fenced](missing-in-fence.md)",
		"```",
		`[broken](missing.md "title") [ok with anchor](index.md#top)`,
		"[ref]: ./gone.md",
		"![img](img/missing.png)",
		"",
	}
)

type docsRow struct {
	Check string
	Path  string
	Line  int
}

// docsKB copies the template's knowledge base to a temp dir and deletes the given paths.
func docsKB(t *testing.T, remove ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, entry := range knowledgeBase {
		src := filepath.Join(goTemplate, entry)
		err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			r, _ := filepath.Rel(goTemplate, p)
			if d.IsDir() {
				return os.MkdirAll(filepath.Join(root, r), 0o755)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(root, r), data, 0o644)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range remove {
		if err := os.RemoveAll(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func docsAppend(t *testing.T, root, rel, text string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(root, filepath.FromSlash(rel)), os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func docsView(found []docscheck.Finding) []docsRow {
	out := []docsRow{}
	for _, f := range found {
		out = append(out, docsRow{f.Check, f.Path, f.Line})
	}
	return out
}

func wantRows(t *testing.T, found []docscheck.Finding, want ...docsRow) {
	t.Helper()
	if want == nil {
		want = []docsRow{}
	}
	if got := docsView(found); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v\n%s", got, want, docscheck.FormatReport(found))
	}
}

func TestDocsTemplateKnowledgeBasePasses(t *testing.T) {
	wantRows(t, docscheck.RunAll(goTemplate, docscheck.DefaultConfig()))
}

func TestDocsRequiredFileMissing(t *testing.T) {
	found := docscheck.CheckRequired(docsKB(t, "docs/SECURITY.md"), docscheck.DefaultConfig())
	wantRows(t, found, docsRow{"required", "docs/SECURITY.md", 0})
	if len(found) == 1 && !strings.Contains(found[0].Fix, "references/project-docs.md") {
		t.Errorf("fix should point at the template: %q", found[0].Fix)
	}
}

func TestDocsRequiredDirMissing(t *testing.T) {
	found := docscheck.CheckRequired(docsKB(t, "docs/exec-plans/completed"), docscheck.DefaultConfig())
	wantRows(t, found, docsRow{"required", "docs/exec-plans/completed", 0})
	if len(found) == 1 && !strings.Contains(found[0].Fix, ".gitkeep") {
		t.Errorf("fix should ask for a .gitkeep: %q", found[0].Fix)
	}
}

func TestDocsAgentsSizeCap(t *testing.T) {
	cfg := docscheck.DefaultConfig()
	root := docsKB(t)
	plant(t, root, map[string]string{"AGENTS.md": strings.Repeat("x\n", 150)})
	wantRows(t, docscheck.CheckAgentsSize(root, cfg))
	plant(t, root, map[string]string{"AGENTS.md": strings.Repeat("x\n", 151)})
	found := docscheck.CheckAgentsSize(root, cfg)
	wantRows(t, found, docsRow{"agents-size", "AGENTS.md", 151})
	if len(found) == 1 && found[0].What != "AGENTS.md has 151 lines (cap 150)" {
		t.Errorf("what: %q", found[0].What)
	}
}

func TestDocsOrphanUntilItsIndexLinksIt(t *testing.T) {
	cfg := docscheck.DefaultConfig()
	root := docsKB(t)
	plant(t, root, map[string]string{"docs/design-docs/orphan.md": "# Orphan\n"})
	wantRows(t, docscheck.CheckReachable(root, cfg), docsRow{"reachable", "docs/design-docs/orphan.md", 0})
	docsAppend(t, root, "docs/design-docs/index.md", "\n[orphan](orphan.md)\n")
	wantRows(t, docscheck.CheckReachable(root, cfg))
}

func TestDocsReachabilityIsTransitiveAndDirLinksMeanTheirIndex(t *testing.T) {
	cfg := docscheck.DefaultConfig()
	root := docsKB(t)
	plant(t, root, map[string]string{
		"docs/exec-plans/active/p/plan.md":      "# P\n[status](STATUS.md)\n",
		"docs/exec-plans/active/p/STATUS.md":    "# S\n[brief](packets/a.md)\n",
		"docs/exec-plans/active/p/packets/a.md": "# A\n",
		"docs/notes/index.md":                   "# Notes\n[b](b.md)\n",
		"docs/notes/b.md":                       "# B\n",
	})
	docsAppend(t, root, "docs/PLANS.md", "\n[p](exec-plans/active/p/plan.md)\n")
	docsAppend(t, root, "docs/README.md", "\n[notes](notes/)\n")
	wantRows(t, docscheck.CheckReachable(root, cfg))
	plant(t, root, map[string]string{"docs/exec-plans/active/p/STATUS.md": "# S\n"})
	wantRows(t, docscheck.CheckReachable(root, cfg), docsRow{"reachable", "docs/exec-plans/active/p/packets/a.md", 0})
}

func TestDocsAgentsMustLinkIndexAndArchitecture(t *testing.T) {
	root := docsKB(t)
	plant(t, root, map[string]string{"AGENTS.md": "# map\n[arch](ARCHITECTURE.md)\n"})
	found := docscheck.CheckReachable(root, docscheck.DefaultConfig())
	wantRows(t, found, docsRow{"reachable", "AGENTS.md", 0})
	if len(found) == 1 && !strings.Contains(found[0].What, "docs/README.md") {
		t.Errorf("what: %q", found[0].What)
	}
}

func docsLegacy(t *testing.T) string {
	t.Helper()
	root := docsKB(t)
	plant(t, root, map[string]string{
		"docs/legacy/index.md": "# Legacy\n[old](OLD.md)\n",
		"docs/legacy/OLD.md":   "# Old\n[gone](../../nowhere.md)\n",
	})
	docsAppend(t, root, "docs/README.md", "\n[legacy](legacy/index.md)\n")
	return root
}

func TestDocsLegacyReachableThroughIndexAndExemptFromLinks(t *testing.T) {
	cfg := docscheck.DefaultConfig()
	root := docsLegacy(t)
	wantRows(t, docscheck.CheckReachable(root, cfg))
	wantRows(t, docscheck.CheckLinks(root, cfg))
}

func TestDocsLegacyDocMissingFromIndex(t *testing.T) {
	root := docsLegacy(t)
	plant(t, root, map[string]string{"docs/legacy/NEW.md": "# New\n"})
	wantRows(t, docscheck.CheckReachable(root, docscheck.DefaultConfig()), docsRow{"reachable", "docs/legacy/NEW.md", 0})
}

func TestDocsLegacyIndexIsLinkChecked(t *testing.T) {
	root := docsLegacy(t)
	docsAppend(t, root, "docs/legacy/index.md", "[gone](GONE.md)\n")
	wantRows(t, docscheck.CheckLinks(root, docscheck.DefaultConfig()), docsRow{"links", "docs/legacy/index.md", 3})
}

func TestDocsLegacyWithoutIndexFailsOnce(t *testing.T) {
	root := docsKB(t)
	plant(t, root, map[string]string{"docs/legacy/OLD.md": "# Old\n"})
	wantRows(t, docscheck.CheckReachable(root, docscheck.DefaultConfig()), docsRow{"reachable", "docs/legacy/index.md", 0})
}

func TestDocsLegacyIndexNobodyLinksIsAnOrphan(t *testing.T) {
	root := docsKB(t)
	plant(t, root, map[string]string{"docs/legacy/index.md": "# Legacy\n[old](OLD.md)\n", "docs/legacy/OLD.md": "# Old\n"})
	wantRows(t, docscheck.CheckReachable(root, docscheck.DefaultConfig()), docsRow{"reachable", "docs/legacy/index.md", 0})
}

func TestDocsBrokenLinksSkipCodeURLsAndAnchors(t *testing.T) {
	root := docsKB(t)
	plant(t, root, map[string]string{"docs/references/notes.md": strings.Join(docsNotesLines, "\n")})
	docsAppend(t, root, "docs/references/index.md", "\n[notes](notes.md)\n")
	found := docscheck.CheckLinks(root, docscheck.DefaultConfig())
	wantRows(t, found,
		docsRow{"links", "docs/references/notes.md", 7},
		docsRow{"links", "docs/references/notes.md", 8},
		docsRow{"links", "docs/references/notes.md", 9})
	if want := "broken link `missing.md` (no `docs/references/missing.md`)"; len(found) > 0 && found[0].What != want {
		t.Errorf("what: %q, want %q", found[0].What, want)
	}
}

func TestDocsLinksCoverClaudeAndArchitecture(t *testing.T) {
	root := docsKB(t)
	docsAppend(t, root, "CLAUDE.md", "[gone](docs/gone.md)\n")
	docsAppend(t, root, "ARCHITECTURE.md", "[gone](docs/gone.md)\n")
	var got []string
	for _, f := range docscheck.CheckLinks(root, docscheck.DefaultConfig()) {
		got = append(got, f.Path)
	}
	if !reflect.DeepEqual(got, []string{"CLAUDE.md", "ARCHITECTURE.md"}) {
		t.Errorf("got %v", got)
	}
}

func TestDocsMarkdownLinks(t *testing.T) {
	type tl struct {
		Target string
		Line   int
	}
	var got []tl
	for _, l := range docscheck.MarkdownLinks(strings.Join(docsNotesLines, "\n")) {
		got = append(got, tl{l.Target, l.Line})
	}
	want := []tl{
		{"index.md", 2}, {"#x", 2}, {"https://example.com", 2}, {"mailto:a@b.c", 2}, {"../generated/", 2},
		{"missing.md", 7}, {"index.md#top", 7}, {"./gone.md", 8}, {"img/missing.png", 9},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
}

func docsWithGenerator(command string) docscheck.Config {
	cfg := docscheck.DefaultConfig()
	cfg.Generators = []docscheck.Generator{{Doc: "docs/generated/schema.md", Command: command}}
	return cfg
}

func docsGenerated(t *testing.T, body string) string {
	t.Helper()
	root := docsKB(t)
	if body != "" {
		plant(t, root, map[string]string{"docs/generated/schema.md": body})
	}
	return root
}

func requireSh(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
}

func TestDocsGeneratedFreshPasses(t *testing.T) {
	requireSh(t)
	wantRows(t, docscheck.CheckGenerated(docsGenerated(t, "v1\n"), docsWithGenerator(`printf 'v1\n'`)))
}

func TestDocsGeneratedStale(t *testing.T) {
	requireSh(t)
	found := docscheck.CheckGenerated(docsGenerated(t, "v0\n"), docsWithGenerator(`printf 'v1\n'`))
	wantRows(t, found, docsRow{"generated", "docs/generated/schema.md", 0})
	if len(found) == 1 && (!strings.Contains(found[0].What, "is stale") || !strings.Contains(found[0].Fix, `printf 'v1\n' > docs/generated/schema.md`)) {
		t.Errorf("what/fix: %q / %q", found[0].What, found[0].Fix)
	}
}

func TestDocsGeneratorFails(t *testing.T) {
	requireSh(t)
	found := docscheck.CheckGenerated(docsGenerated(t, "v1\n"), docsWithGenerator("echo boom >&2; exit 3"))
	wantRows(t, found, docsRow{"generated", "docs/generated/schema.md", 0})
	if want := "generator for `docs/generated/schema.md` failed (exit 3: boom)"; len(found) == 1 && found[0].What != want {
		t.Errorf("what: %q, want %q", found[0].What, want)
	}
}

func TestDocsGeneratedDeclaredButMissing(t *testing.T) {
	found := docscheck.CheckGenerated(docsGenerated(t, ""), docsWithGenerator(`printf 'v1\n'`))
	if want := "generated doc `docs/generated/schema.md` is missing"; len(found) != 1 || found[0].What != want {
		t.Errorf("got %+v, want one %q", docsView(found), want)
	}
}

func TestDocsGeneratedUndeclared(t *testing.T) {
	found := docscheck.CheckGenerated(docsGenerated(t, "v1\n"), docscheck.DefaultConfig())
	wantRows(t, found, docsRow{"generated", "docs/generated/schema.md", 0})
	if len(found) == 1 && !strings.Contains(found[0].What, "has no generator") {
		t.Errorf("what: %q", found[0].What)
	}
}

func runDocsCLI(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"run", "./tools/docscheck"}, args...)...)
	cmd.Dir = goTemplate
	out, err := cmd.Output()
	if exitErr, ok := err.(*exec.ExitError); ok {
		return string(out), exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), 0
}

func TestDocsCLI(t *testing.T) {
	requireSh(t)
	if out, code := runDocsCLI(t, "--root", "."); code != 0 {
		t.Errorf("template: exit %d\n%s", code, out)
	}
	out, code := runDocsCLI(t, "--root", docsKB(t, "docs/SECURITY.md"))
	if code != 1 || !strings.Contains(out, "FAIL  docs required  docs/SECURITY.md:0") || !strings.Contains(out, "      fix:  ") {
		t.Errorf("broken copy: exit %d\n%s", code, out)
	}
	root := docsGenerated(t, "v0\n")
	config := filepath.Join(root, "docs-config.json")
	plant(t, root, map[string]string{"docs-config.json": `{"generators": [{"doc": "docs/generated/schema.md", "command": "printf 'v1\\n'"}]}`})
	out, code = runDocsCLI(t, "--root", root, "--config", config, "--format", "json")
	var found []docscheck.Finding
	if err := json.Unmarshal([]byte(out), &found); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	var checks []string
	for _, f := range found {
		checks = append(checks, f.Check)
	}
	if code != 1 || !reflect.DeepEqual(checks, []string{"reachable", "generated"}) {
		t.Errorf("exit %d, checks %v", code, checks)
	}
}
