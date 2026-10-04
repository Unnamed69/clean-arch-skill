package checks

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Finding is one docs-check failure; Fix is its remediation.
type Finding struct {
	Check string `json:"check"`
	Path  string `json:"path"`
	Line  int    `json:"line"`
	What  string `json:"what"`
	Fix   string `json:"fix"`
}

// NamedCheck is one docs check; Checks lists them in report order.
type NamedCheck struct {
	Name string
	Run  func(root string, cfg Config) []Finding
}

// Checks are the docs checks, in report order.
var Checks = []NamedCheck{
	{"required", CheckRequired},
	{"agents-size", CheckAgentsSize},
	{"reachable", CheckReachable},
	{"links", CheckLinks},
	{"generated", CheckGenerated},
}

// RunAll runs every docs check against root.
func RunAll(root string, cfg Config) []Finding {
	var out []Finding
	for _, c := range Checks {
		out = append(out, c.Run(root, cfg)...)
	}
	return out
}

// ---- filesystem helpers ----

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func readText(p string) string {
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(data)
}

func relPath(root, abs string) string {
	r, err := filepath.Rel(root, abs)
	if err != nil {
		return filepath.ToSlash(abs)
	}
	return filepath.ToSlash(r)
}

func isUnder(abs, dir string) bool {
	return abs == dir || strings.HasPrefix(abs, dir+string(filepath.Separator))
}

// walk lists every file under dir, sorted; dot entries skipped.
func walk(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		if e.IsDir() {
			out = append(out, walk(p)...)
		} else if e.Type().IsRegular() {
			out = append(out, p)
		}
	}
	return out
}

func walkMarkdown(dir string) []string {
	var out []string
	for _, f := range walk(dir) {
		if strings.HasSuffix(f, ".md") {
			out = append(out, f)
		}
	}
	return out
}

// canonical maps a link to a directory onto its index.md (else README.md).
func canonical(p string) string {
	if !isDir(p) {
		return p
	}
	for _, name := range []string{"index.md", "README.md"} {
		if isFile(filepath.Join(p, name)) {
			return filepath.Join(p, name)
		}
	}
	return p
}

func resolveLink(root, from, target string) string {
	if strings.HasPrefix(target, "/") {
		return filepath.Join(root, filepath.FromSlash(target))
	}
	return filepath.Join(filepath.Dir(from), filepath.FromSlash(target))
}

// linkedPaths returns the canonical absolute paths of the local links in file.
func linkedPaths(root, file string) map[string]bool {
	out := map[string]bool{}
	for _, l := range MarkdownLinks(readText(file)) {
		if t, ok := LocalTarget(l.Target); ok {
			out[canonical(resolveLink(root, file, t))] = true
		}
	}
	return out
}

// ---- checks ----

// CheckRequired fails on a missing required file or directory.
func CheckRequired(root string, cfg Config) []Finding {
	var out []Finding
	for _, f := range cfg.RequiredFiles {
		if isFile(filepath.Join(root, f)) {
			continue
		}
		out = append(out, Finding{"required", f, 0,
			fmt.Sprintf("missing required file `%s`", f),
			"write it from its fill-in template (clean-arch skill, references/project-docs.md) and link it from its index"})
	}
	for _, d := range cfg.RequiredDirs {
		if isDir(filepath.Join(root, d)) {
			continue
		}
		out = append(out, Finding{"required", d, 0,
			fmt.Sprintf("missing required directory `%s/`", d),
			"create it with an empty `.gitkeep` inside (git does not track empty directories)"})
	}
	return out
}

// CheckAgentsSize fails when AgentsFile exceeds AgentsMaxLines.
func CheckAgentsSize(root string, cfg Config) []Finding {
	p := filepath.Join(root, cfg.AgentsFile)
	if !isFile(p) {
		return nil
	}
	text := strings.TrimSuffix(strings.ReplaceAll(readText(p), "\r\n", "\n"), "\n")
	lines := 0
	if text != "" {
		lines = strings.Count(text, "\n") + 1
	}
	if lines <= cfg.AgentsMaxLines {
		return nil
	}
	return []Finding{{"agents-size", cfg.AgentsFile, cfg.AgentsMaxLines + 1,
		fmt.Sprintf("%s has %d lines (cap %d)", cfg.AgentsFile, lines, cfg.AgentsMaxLines),
		fmt.Sprintf("%s is a map, not a manual: move the detail into the doc under %s/ that owns it and link it (aim for ~100 lines)", cfg.AgentsFile, cfg.DocsDir)}}
}

// CheckReachable fails when AgentsFile misses an entry link, a doc under DocsDir is not reachable
// from DocsIndex through relative links, or the frozen legacy folder is not fully indexed.
func CheckReachable(root string, cfg Config) []Finding {
	var out []Finding
	agents := filepath.Join(root, cfg.AgentsFile)
	if isFile(agents) {
		linked := linkedPaths(root, agents)
		for _, want := range cfg.AgentsLinks {
			if linked[filepath.Join(root, want)] {
				continue
			}
			out = append(out, Finding{"reachable", cfg.AgentsFile, 0,
				fmt.Sprintf("%s does not link `%s`", cfg.AgentsFile, want),
				fmt.Sprintf("add a markdown link to it (`[%s](%s)`): agents enter the knowledge base through %s", want, want, cfg.AgentsFile)})
		}
	}

	index := filepath.Join(root, cfg.DocsIndex)
	if !isFile(index) {
		return out // reported by CheckRequired
	}
	docs := filepath.Join(root, cfg.DocsDir)
	legacy, legacyIndex := "", ""
	if cfg.LegacyDir != "" {
		legacy = filepath.Join(root, cfg.LegacyDir)
		legacyIndex = filepath.Join(legacy, "index.md")
	}
	frozen := func(p string) bool { return legacy != "" && isUnder(p, legacy) && p != legacyIndex }

	reached := map[string]bool{index: true}
	queue := []string{index}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if frozen(cur) {
			continue // a frozen doc's own links are not followed
		}
		for p := range linkedPaths(root, cur) {
			if reached[p] || !strings.HasSuffix(p, ".md") || !isFile(p) || !isUnder(p, docs) {
				continue
			}
			reached[p] = true
			queue = append(queue, p)
		}
	}

	legacyExists := legacy != "" && isDir(legacy)
	legacyIndexed := legacyExists && isFile(legacyIndex)
	if legacyExists && !legacyIndexed {
		out = append(out, Finding{"reachable", cfg.LegacyDir + "/index.md", 0,
			fmt.Sprintf("frozen legacy folder `%s/` has no index.md", cfg.LegacyDir),
			fmt.Sprintf("write %s/index.md listing every file in the folder (references/project-docs.md) and link it from %s", cfg.LegacyDir, cfg.DocsIndex)})
	}
	listed := map[string]bool{}
	if legacyIndexed {
		listed = linkedPaths(root, legacyIndex)
	}

	for _, f := range walkMarkdown(docs) {
		rel := relPath(root, f)
		if frozen(f) {
			if legacyIndexed && !listed[f] {
				out = append(out, Finding{"reachable", rel, 0,
					fmt.Sprintf("legacy doc `%s` is not listed in `%s/index.md`", rel, cfg.LegacyDir),
					fmt.Sprintf("add a row linking it to %s/index.md: the frozen folder is reachable only through its index", cfg.LegacyDir)})
			}
			continue
		}
		if reached[f] {
			continue
		}
		out = append(out, Finding{"reachable", rel, 0,
			fmt.Sprintf("orphan doc: `%s` is not reachable from `%s`", rel, cfg.DocsIndex),
			fmt.Sprintf("link it from its folder's index.md/README.md (or from %s); a doc no index reaches is a doc no agent reads", cfg.DocsIndex)})
	}
	return out
}

// CheckLinks fails on a relative link that does not resolve, in LinkCheckedFiles and docs/**
// (the frozen legacy folder exempt, its index checked).
func CheckLinks(root string, cfg Config) []Finding {
	legacy, legacyIndex := "", ""
	if cfg.LegacyDir != "" {
		legacy = filepath.Join(root, cfg.LegacyDir)
		legacyIndex = filepath.Join(legacy, "index.md")
	}
	var files []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			files = append(files, p)
		}
	}
	for _, f := range cfg.LinkCheckedFiles {
		if p := filepath.Join(root, f); isFile(p) {
			add(p)
		}
	}
	for _, f := range walkMarkdown(filepath.Join(root, cfg.DocsDir)) {
		if legacy != "" && isUnder(f, legacy) && f != legacyIndex {
			continue // frozen
		}
		add(f)
	}
	var out []Finding
	for _, file := range files {
		for _, l := range MarkdownLinks(readText(file)) {
			t, ok := LocalTarget(l.Target)
			if !ok {
				continue
			}
			abs := resolveLink(root, file, t)
			if _, err := os.Stat(abs); err == nil {
				continue
			}
			out = append(out, Finding{"links", relPath(root, file), l.Line,
				fmt.Sprintf("broken link `%s` (no `%s`)", l.Target, relPath(root, abs)),
				"point it at an existing path, relative to the linking file, or drop it; after moving a doc, update every link to it"})
		}
	}
	return out
}

func tail(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) > 5 {
		lines = lines[len(lines)-5:]
	}
	return strings.Join(lines, " | ")
}

// generate runs command from root; ok is false (with why = "exit <code>: <detail>") unless it exits 0.
func generate(root, command string) (stdout []byte, why string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = root
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err == nil {
		return out, "", true
	}
	if exitErr, isExit := err.(*exec.ExitError); isExit && exitErr.ExitCode() >= 0 {
		return nil, fmt.Sprintf("exit %d: %s", exitErr.ExitCode(), tail(errBuf.String())), false
	}
	return nil, fmt.Sprintf("exit none: %v", err), false
}

// CheckGenerated fails when a declared generated doc is missing, its generator fails or its
// content differs from the generator's output, and on a file under GeneratedDir no generator declares.
func CheckGenerated(root string, cfg Config) []Finding {
	var out []Finding
	declared := map[string]bool{}
	for _, g := range cfg.Generators {
		doc := path.Clean(g.Doc)
		declared[doc] = true
		abs := filepath.Join(root, filepath.FromSlash(doc))
		regenerate := fmt.Sprintf("`%s > %s`", g.Command, doc)
		if !isFile(abs) {
			out = append(out, Finding{"generated", doc, 0,
				fmt.Sprintf("generated doc `%s` is missing", doc),
				fmt.Sprintf("generate it (%s) and list it in %s/README.md", regenerate, cfg.GeneratedDir)})
			continue
		}
		stdout, why, ok := generate(root, g.Command)
		if !ok {
			out = append(out, Finding{"generated", doc, 0,
				fmt.Sprintf("generator for `%s` failed (%s)", doc, why),
				fmt.Sprintf("fix `%s` so it prints the doc on stdout and exits 0, then regenerate", g.Command)})
			continue
		}
		if readText(abs) == string(stdout) {
			continue
		}
		out = append(out, Finding{"generated", doc, 0,
			fmt.Sprintf("`%s` is stale: it differs from the output of `%s`", doc, g.Command),
			fmt.Sprintf("regenerate it (%s) and commit it with the change that made it stale; never edit a generated doc by hand", regenerate)})
	}
	generated := filepath.Join(root, cfg.GeneratedDir)
	for _, f := range walk(generated) {
		rel := relPath(root, f)
		if f == filepath.Join(generated, "README.md") || declared[rel] {
			continue
		}
		out = append(out, Finding{"generated", rel, 0,
			fmt.Sprintf("`%s` has no generator", rel),
			fmt.Sprintf("declare it in the docs check config `generators` (doc + a command printing it), or move a hand-written doc out of %s/", cfg.GeneratedDir)})
	}
	return out
}
