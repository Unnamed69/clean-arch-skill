// Command archcheck is the Go kit's audit CLI. Same flags, same report shape, same exit-code
// convention as the Python (`arch_checks.py`) and TypeScript (`arch-checks.ts`) kits. The actual
// checks live in the sibling `checks` package (a plain library) so both this CLI AND
// selftest/go (a separate Go module) can import them — Go forbids importing a `package main`.
//
// Inside a project that vendored this tool:
//
//	go run ./tools/archcheck --root .
//
// Audited from the skill directory against any other repo (no vendoring needed):
//
//	cd ~/.claude/skills/clean-arch/templates/go && go run ./tools/archcheck --root /path/to/repo
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"example.com/app/tools/archcheck/checks"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	fs := flag.NewFlagSet("archcheck", flag.ContinueOnError)
	root := fs.String("root", "", "repo root to audit (required)")
	configPath := fs.String("config", "", "JSON file overriding DefaultConfig() fields (RP-1..RP-6, RP-8, CA-23); default: <root>/archcheck.json if present")
	format := fs.String("format", "text", "text|json")
	writeBaseline := fs.Bool("write-baseline", false, "write the current findings as the RP-4 ratchet baseline and exit")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(argv); err != nil {
		return 2
	}
	if *root == "" {
		fmt.Fprintln(os.Stderr, "archcheck: --root is required")
		return 2
	}

	// --config overlays DefaultConfig and replaces the auto-loaded <root>/archcheck.json; without
	// it, that file is applied when present (ProjectConfig), else the kit defaults.
	var cfg checks.Config
	var err error
	if *configPath != "" {
		cfg, err = checks.LoadConfig(*configPath, false)
	} else {
		cfg, err = checks.ProjectConfig(*root)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "archcheck:", err)
		return 2
	}

	c, err := checks.NewCtx(*root, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "archcheck:", err)
		return 2
	}

	if !c.HasAnyRing() {
		findings := checks.SmellScan(c)
		header := "unlayered: smell scan; see references/refactor-playbook.md step 1"
		if *format == "json" {
			out, _ := json.MarshalIndent(map[string]any{"header": header, "findings": findings}, "", "  ")
			fmt.Println(string(out))
		} else {
			fmt.Println(header)
			fmt.Println(checks.FormatReport(findings, nil))
		}
		if len(findings) > 0 {
			return 1
		}
		return 0
	}

	if *writeBaseline {
		byRule := checks.RunMechanicalChecks(c)
		var all []checks.Finding
		for _, fs := range byRule {
			all = append(all, fs...)
		}
		all = append(all, checks.CheckRP1RingRegistry(c)...)
		all = append(all, checks.CheckRP5WiringModule(c)...)
		all = checks.DedupeFindings(all)
		kept, _ := checks.ApplyExceptions(all, cfg.ArchExceptions)
		baselinePath := *root + string(os.PathSeparator) + cfg.BaselineFile
		if err := checks.WriteBaseline(baselinePath, kept); err != nil {
			fmt.Fprintln(os.Stderr, "archcheck:", err)
			return 2
		}
		fmt.Printf("wrote %d entries to %s\n", len(kept), baselinePath)
		return 0
	}

	findings, naRules := checks.RunAll(c, cfg)
	if *format == "json" {
		out, _ := json.MarshalIndent(findings, "", "  ")
		fmt.Println(string(out))
	} else {
		fmt.Println(checks.FormatReport(findings, naRules))
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}
