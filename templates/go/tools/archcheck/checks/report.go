package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Finding is one violation or meta-finding. Mirrors the Python/TS kits' Finding exactly (same
// fields, same Key shape) so the report format and baseline/exception mechanics are identical
// across all three kits.
type Finding struct {
	RuleID string
	Name   string
	Path   string // POSIX-relative to repo root
	Line   int
	What   string
	Fix    string
	Symbol string // optional stable token for baseline/exception keys
	Review bool   // true => reported as REVIEW, never FAIL (e.g. CA-10's build-tag-stub shape)
}

// Key is the exact baseline-entry / exception-match shape: "RULE-ID path[:symbol]".
func (f Finding) Key() string {
	if f.Symbol != "" {
		return fmt.Sprintf("%s %s:%s", f.RuleID, f.Path, f.Symbol)
	}
	return fmt.Sprintf("%s %s", f.RuleID, f.Path)
}

// DedupeFindings collapses findings that are the same (RuleID, Path, Line, What) — e.g. CA-09's
// service-locator scan matching two patterns on one line would otherwise report the same line
// twice (the exact bug Part A of this skill fixed in the Python/TS kits). Order-preserving: keeps
// the first occurrence.
func DedupeFindings(findings []Finding) []Finding {
	type key struct {
		rule, path, what string
		line             int
	}
	seen := map[key]bool{}
	out := make([]Finding, 0, len(findings))
	for _, f := range findings {
		k := key{f.RuleID, f.Path, f.What, f.Line}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	return out
}

// FormatReport renders findings as FAIL/REVIEW lines, ranked S1->S4 then by rule id, path, line,
// followed by N/A lines for rules not adopted by this project. A finding's own Review flag (not
// its rule id) decides FAIL vs REVIEW — CA-10 has both shapes.
func FormatReport(findings []Finding, naRules []string) string {
	order := map[string]int{"S1": 0, "S2": 1, "S3": 2, "S4": 3}
	sorted := make([]Finding, len(findings))
	copy(sorted, findings)
	sort.Slice(sorted, func(i, j int) bool {
		oi, oj := order[Severity[sorted[i].RuleID]], order[Severity[sorted[j].RuleID]]
		if oi == 0 && Severity[sorted[i].RuleID] == "" {
			oi = 4
		}
		if oj == 0 && Severity[sorted[j].RuleID] == "" {
			oj = 4
		}
		if oi != oj {
			return oi < oj
		}
		if sorted[i].RuleID != sorted[j].RuleID {
			return sorted[i].RuleID < sorted[j].RuleID
		}
		if sorted[i].Path != sorted[j].Path {
			return sorted[i].Path < sorted[j].Path
		}
		return sorted[i].Line < sorted[j].Line
	})
	var b strings.Builder
	for _, f := range sorted {
		label := "FAIL "
		if f.Review {
			label = "REVIEW"
		}
		fmt.Fprintf(&b, "%s %s %s  %s:%d\n", label, f.RuleID, f.Name, f.Path, f.Line)
		fmt.Fprintf(&b, "      what: %s\n", f.What)
		fmt.Fprintf(&b, "      fix:  %s\n", f.Fix)
	}
	sortedNA := append([]string(nil), naRules...)
	sort.Strings(sortedNA)
	for _, id := range sortedNA {
		fmt.Fprintf(&b, "N/A   %s  not adopted by this project\n", id)
	}
	return strings.TrimRight(b.String(), "\n")
}

// ApplyExceptions returns (kept, staleExceptionFindings). A finding matched by an exception is
// dropped from kept (RP-3: tolerated, not a FAIL); an exception matching nothing in `findings`
// is reported as RP-3 ("exception <rule> <path> matches nothing; delete it").
func ApplyExceptions(findings []Finding, exceptions []ArchException) (kept []Finding, stale []Finding) {
	matchedIdx := map[int]bool{}
	for _, exc := range exceptions {
		matchedAny := false
		for i, f := range findings {
			if exc.Rule == f.RuleID && strings.Contains(f.Key(), exc.Path) {
				matchedIdx[i] = true
				matchedAny = true
			}
		}
		if !matchedAny {
			stale = append(stale, Finding{
				RuleID: "RP-3",
				Name:   "stale-exception",
				Path:   exc.Path,
				Line:   0,
				What:   fmt.Sprintf("exception %s %s matches nothing", exc.Rule, exc.Path),
				Fix:    "delete it (RP-3)",
				Symbol: exc.Path,
			})
		}
	}
	for i, f := range findings {
		if !matchedIdx[i] {
			kept = append(kept, f)
		}
	}
	return kept, stale
}

// ApplyBaseline returns (newViolations, resolvedFindings). newViolations are `findings` whose Key
// is not in the baseline file. resolvedFindings are RP-4 findings for a baseline entry that no
// longer matches anything current — the ratchet is shrink-only, so a fixed violation must be
// removed from the baseline, not left there.
func ApplyBaseline(findings []Finding, baselinePath string) (newViolations []Finding, resolved []Finding) {
	data, err := os.ReadFile(baselinePath)
	if err != nil {
		return findings, nil
	}
	entries := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		entries[line] = true
	}
	currentKeys := map[string]bool{}
	for _, f := range findings {
		currentKeys[f.Key()] = true
		if !entries[f.Key()] {
			newViolations = append(newViolations, f)
		}
	}
	var resolvedKeys []string
	for k := range entries {
		if !currentKeys[k] {
			resolvedKeys = append(resolvedKeys, k)
		}
	}
	sort.Strings(resolvedKeys)
	for _, k := range resolvedKeys {
		parts := strings.SplitN(k, " ", 2)
		pathPart := k
		if len(parts) == 2 {
			pathPart = strings.SplitN(parts[1], ":", 2)[0]
		}
		resolved = append(resolved, Finding{
			RuleID: "RP-4",
			Name:   "baseline-ratchet",
			Path:   pathPart,
			Line:   0,
			What:   fmt.Sprintf("baseline entry resolved: %s", k),
			Fix:    "remove it from the baseline file (RP-4)",
			Symbol: k,
		})
	}
	return newViolations, resolved
}

// WriteBaseline writes every kept finding's Key, sorted, one per line.
func WriteBaseline(baselinePath string, kept []Finding) error {
	keys := make([]string, len(kept))
	for i, f := range kept {
		keys[i] = f.Key()
	}
	sort.Strings(keys)
	return os.WriteFile(baselinePath, []byte(strings.Join(keys, "\n")+"\n"), 0o644)
}

// CheckRP1RingRegistry asserts every top-level dir under SrcRoot is a registered ring (or
// ignored) and every registered ring's glob matched >=1 file (a moved ring fails, not passes
// empty).
func CheckRP1RingRegistry(c *Ctx) []Finding {
	var findings []Finding
	absSrc := filepath.Join(c.RepoRoot, c.Config.SrcRoot)
	if entries, err := os.ReadDir(absSrc); err == nil {
		ringTops := map[string]bool{}
		for _, cfg := range c.Config.ArchRings {
			ringTops[strings.SplitN(cfg.Path, "/", 2)[0]] = true
		}
		ignored := map[string]bool{}
		for _, d := range c.Config.IgnoredTopDirs {
			ignored[d] = true
		}
		for _, e := range entries {
			if !e.IsDir() || ringTops[e.Name()] || ignored[e.Name()] {
				continue
			}
			findings = append(findings, Finding{
				RuleID: "RP-1", Name: "ring-registry",
				Path: c.Config.SrcRoot + "/" + e.Name(), Line: 0,
				What:   fmt.Sprintf("unknown package '%s' under %s", e.Name(), c.Config.SrcRoot),
				Fix:    "register it as a ring in Config.ArchRings, or add it to Config.IgnoredTopDirs (RP-1)",
				Symbol: e.Name(),
			})
		}
	}
	for name, cfg := range c.Config.ArchRings {
		if len(c.FilesInRing(name)) == 0 {
			findings = append(findings, Finding{
				RuleID: "RP-1", Name: "ring-registry",
				Path: c.Config.SrcRoot + "/" + cfg.Path, Line: 0,
				What:   fmt.Sprintf("ring '%s' matched no files", name),
				Fix:    "the ring moved or was renamed; update Config.ArchRings (RP-1)",
				Symbol: name,
			})
		}
	}
	return findings
}

// CheckRP5WiringModule asserts the configured wiring module file exists.
func CheckRP5WiringModule(c *Ctx) []Finding {
	if _, err := os.Stat(filepath.Join(c.RepoRoot, c.Config.WiringModule)); err == nil {
		return nil
	}
	return []Finding{{
		RuleID: "RP-5", Name: "wiring-module",
		Path: c.Config.WiringModule, Line: 0,
		What:   fmt.Sprintf("wiring module not found at %s", c.Config.WiringModule),
		Fix:    "update Config.WiringModule (RP-5)",
		Symbol: "wiring_module",
	}}
}
