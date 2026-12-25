package checks

import "path/filepath"

// MechanicalChecks is every rule this tool checks mechanically. CA-19 is deliberately absent:
// `go vet ./...` + `go build ./...` (with internal/testsupport built as part of the normal test
// build) already covers it — see lang/go.md §CA-19 in Go form. CA-20 is also absent: rules.md
// itself calls it review-only ("no cheap mechanical proof of enterprise vs application"; audit by
// listing domain/ classes with their consumers) — see lang/go.md §Checks. CA-18 stays in the map
// but returns nil (n/a, never FAIL) unless Config.QueriesDir is set, same convention as the
// Python/TS kits; CA-23 likewise returns nil unless Config.Placements is set, CA-24 outside a git
// work tree (or without git on PATH), CA-25 when Config.NegatedCompoundCheck is off, CA-30 when
// Config.FlagArgumentCheck is off.
var MechanicalChecks = map[string]func(*Ctx) []Finding{
	"CA-01": CheckCA01,
	"CA-02": CheckCA02,
	"CA-03": CheckCA03,
	"CA-04": CheckCA04,
	"CA-05": CheckCA05,
	"CA-06": CheckCA06,
	"CA-07": CheckCA07,
	"CA-08": CheckCA08,
	"CA-09": CheckCA09,
	"CA-10": CheckCA10,
	"CA-11": CheckCA11,
	"CA-12": CheckCA12,
	"CA-13": CheckCA13,
	"CA-14": CheckCA14,
	"CA-15": CheckCA15,
	"CA-16": CheckCA16,
	"CA-17": CheckCA17,
	"CA-18": CheckCA18,
	"CA-21": CheckCA21,
	"CA-22": CheckCA22,
	"CA-23": CheckCA23,
	"CA-24": CheckCA24,
	"CA-25": CheckCA25,
	"CA-30": CheckCA30,
}

// RunMechanicalChecks runs every check in MechanicalChecks and returns rule id -> findings (nil
// for a rule that ran but found nothing OR that is N/A for this project, e.g. CA-18 with no
// QueriesDir configured — the caller tells the two apart the same way the Python/TS kits do: an
// N/A rule is one whose check function is defined to always return nil until a config field is
// set, documented per rule in lang/go.md).
func RunMechanicalChecks(c *Ctx) map[string][]Finding {
	out := make(map[string][]Finding, len(MechanicalChecks))
	for id, fn := range MechanicalChecks {
		out[id] = fn(c)
	}
	return out
}

// ArchTestFailures runs check on c and returns its FAIL findings left after c.Config.ArchExceptions
// (ApplyExceptions, as RunAll applies them for the CLI); REVIEW findings are dropped. The arch
// test fails on exactly these, so an RP-3 exception the CLI tolerates passes the test too.
func ArchTestFailures(c *Ctx, check func(*Ctx) []Finding) []Finding {
	kept, _ := ApplyExceptions(check(c), c.Config.ArchExceptions)
	var fails []Finding
	for _, f := range kept {
		if !f.Review {
			fails = append(fails, f)
		}
	}
	return fails
}

// StaleExceptions returns one RP-3 finding per c.Config.ArchExceptions entry that matches no
// finding of any mechanical check (REVIEW findings count as matches). The arch test fails on
// these, as the CLI reports them and the Python/TypeScript arch tests fail on them.
func StaleExceptions(c *Ctx) []Finding {
	var all []Finding
	for _, fn := range MechanicalChecks {
		all = append(all, fn(c)...)
	}
	_, stale := ApplyExceptions(all, c.Config.ArchExceptions)
	return stale
}

// RunAll runs every mechanical check plus the RP-1/RP-5 meta-checks, in the layered pipeline
// (mechanical checks -> meta-checks -> exceptions -> baseline -> dedupe). Used by both the CLI
// and the self-test driver.
func RunAll(c *Ctx, cfg Config) (findings []Finding, naRules []string) {
	byRule := RunMechanicalChecks(c)
	if cfg.QueriesDir == "" {
		naRules = append(naRules, "CA-18")
	}
	if len(cfg.Placements) == 0 {
		naRules = append(naRules, "CA-23")
	}
	if !SourcesTrackedApplicable(c.RepoRoot) {
		naRules = append(naRules, "CA-24")
	}
	if !cfg.NegatedCompoundCheck {
		naRules = append(naRules, "CA-25")
	}
	if !cfg.FlagArgumentCheck {
		naRules = append(naRules, "CA-30")
	}
	var all []Finding
	for _, fs := range byRule {
		all = append(all, fs...)
	}
	all = append(all, CheckRP1RingRegistry(c)...)
	all = append(all, CheckRP5WiringModule(c)...)
	all = DedupeFindings(all)

	kept, stale := ApplyExceptions(all, cfg.ArchExceptions)
	baselinePath := ""
	if cfg.BaselineFile != "" {
		baselinePath = filepath.Join(c.RepoRoot, cfg.BaselineFile)
	}
	newViolations, resolved := ApplyBaseline(kept, baselinePath)
	findings = append(findings, newViolations...)
	findings = append(findings, stale...)
	findings = append(findings, resolved...)
	return findings, naRules
}
