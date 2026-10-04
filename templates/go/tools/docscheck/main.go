// Command docscheck is the Go kit's docs-check CLI. Same flags, report shape and exit codes as
// the Python (`docs_check.py`) and TypeScript (`docs-check.ts`) kits; the checks live in the
// sibling `checks` library so selftest/go can import them.
//
//	go run ./tools/docscheck --root . [--config <json>] [--format text|json]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"example.com/app/tools/docscheck/checks"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	fs := flag.NewFlagSet("docscheck", flag.ContinueOnError)
	root := fs.String("root", "", "repo (or service) root to check (required)")
	configPath := fs.String("config", "", "JSON file overriding DefaultConfig() fields")
	format := fs.String("format", "text", "text|json")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(argv); err != nil {
		return 2
	}
	if *root == "" || (*format != "text" && *format != "json") {
		fmt.Fprintln(os.Stderr, "usage: docscheck --root <repo> [--config <json>] [--format text|json]")
		return 2
	}
	cfg := checks.DefaultConfig()
	if *configPath != "" {
		var err error
		if cfg, err = checks.LoadConfig(*configPath); err != nil {
			fmt.Fprintln(os.Stderr, "docscheck:", err)
			return 2
		}
	}
	abs, err := filepath.Abs(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "docscheck:", err)
		return 2
	}
	findings := checks.RunAll(abs, cfg)
	if *format == "json" {
		if findings == nil {
			findings = []checks.Finding{}
		}
		out, _ := json.MarshalIndent(findings, "", "  ")
		fmt.Println(string(out))
	} else {
		fmt.Println(checks.FormatReport(findings))
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}
