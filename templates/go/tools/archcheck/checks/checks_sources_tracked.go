package checks

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const ca24Name = "sources-are-tracked"

// buildFiles are the repo-root build inputs CA-24 checks when they exist.
var buildFiles = []string{"go.mod", "go.sum", "Dockerfile"}

// SourcesTrackedApplicable reports whether CA-24 can run at repoRoot: git is on PATH and
// repoRoot is inside a git work tree. RunAll reports CA-24 N/A otherwise.
func SourcesTrackedApplicable(repoRoot string) bool {
	if _, err := exec.LookPath("git"); err != nil {
		return false
	}
	cmd := exec.Command("git", "rev-parse", "--is-inside-work-tree")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// CheckCA24 sources-are-tracked: no hand-written .go file and no existing build file is matched
// by .gitignore — an ignored source is missing from every checkout and image while local tests
// stay green. One `git check-ignore --stdin -v` run in the repo root; nil when N/A.
func CheckCA24(c *Ctx) []Finding {
	if !SourcesTrackedApplicable(c.RepoRoot) {
		return nil
	}
	paths := trackedCandidates(c)
	if len(paths) == 0 {
		return nil
	}
	cmd := exec.Command("git", "check-ignore", "--stdin", "-v")
	cmd.Dir = c.RepoRoot
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\n") + "\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return ignoredSourceFindings(stdout.String())
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 1:
		return nil
	default:
		code, detail := -1, strings.TrimSpace(stderr.String())
		if exitErr != nil {
			code = exitErr.ExitCode()
		}
		if detail == "" {
			detail = err.Error()
		}
		return []Finding{{
			RuleID: "CA-24", Name: ca24Name, Path: ".gitignore", Line: 0,
			What:   fmt.Sprintf("git check-ignore failed (exit %d): %s", code, detail),
			Fix:    "fix the git error and rerun",
			Symbol: "git-check-ignore",
		}}
	}
}

// trackedCandidates lists every hand-written .go file Ctx parsed plus each build file present,
// repo-root relative and sorted.
func trackedCandidates(c *Ctx) []string {
	var paths []string
	for _, f := range c.Files() {
		paths = append(paths, f.Rel)
	}
	for _, name := range buildFiles {
		if _, err := os.Stat(filepath.Join(c.RepoRoot, name)); err == nil {
			paths = append(paths, name)
		}
	}
	sort.Strings(paths)
	return paths
}

// ignoredSourceFindings parses `git check-ignore -v` lines ("<source>:<line>:<pattern>\t<path>"),
// one finding per ignored path. A negated-pattern match ("!x") re-includes the path and is skipped.
func ignoredSourceFindings(out string) []Finding {
	var findings []Finding
	for _, line := range strings.Split(out, "\n") {
		rule, path, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		source, linePattern, ok := splitIgnoreRule(rule)
		if !ok || reincludes(linePattern) {
			continue
		}
		findings = append(findings, Finding{
			RuleID: "CA-24", Name: ca24Name, Path: path, Line: 0,
			What:   fmt.Sprintf("`%s` is ignored by `%s:%s`", path, source, linePattern),
			Fix:    "rename the package after what it holds (`build_info`, not `build`) or narrow the .gitignore pattern",
			Symbol: path,
		})
	}
	sort.Slice(findings, func(i, j int) bool { return findings[i].Path < findings[j].Path })
	return findings
}

// splitIgnoreRule splits "<source>:<line>:<pattern>" into (source, "<line>:<pattern>"). The
// source may itself contain ':', so the split is at the first ":<digits>:".
func splitIgnoreRule(rule string) (source, linePattern string, ok bool) {
	for i := 0; i < len(rule); i++ {
		if rule[i] != ':' {
			continue
		}
		num, rest, found := strings.Cut(rule[i+1:], ":")
		if !found {
			return "", "", false
		}
		if _, err := strconv.Atoi(num); err == nil {
			return rule[:i], num + ":" + rest, true
		}
	}
	return "", "", false
}

// reincludes reports whether "<line>:<pattern>" is a negated pattern, which un-ignores the path.
func reincludes(linePattern string) bool {
	_, pattern, _ := strings.Cut(linePattern, ":")
	return strings.HasPrefix(pattern, "!")
}
