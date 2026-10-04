// Package checks is the docs check: the repository knowledge base (AGENTS.md map + docs/ system
// of record) is complete, linked and fresh. Separate from the architecture checks: no CA id, no
// ratchet. Layout and fill-in templates: the clean-arch skill, references/project-docs.md. Content
// drift (a doc that no longer matches the code) is the doc-gardening pass, not this check.
// Mirrors templates/typescript/tests/docs/docs-check.ts and templates/python/tests/docs/docs_check.py.
package checks

import (
	"encoding/json"
	"fmt"
	"os"
)

// Generator is a generated doc: Command (run by `sh -c` from the repo root) prints its exact content.
type Generator struct {
	Doc     string `json:"doc"`
	Command string `json:"command"`
}

// Config holds every path relative to the repo (or service) root.
type Config struct {
	AgentsFile     string `json:"agents_file"`
	AgentsMaxLines int    `json:"agents_max_lines"`
	// AgentsLinks must be linked from AgentsFile: agents enter the knowledge base through the map.
	AgentsLinks   []string `json:"agents_links"`
	RequiredFiles []string `json:"required_files"`
	// RequiredDirs: git does not track empty dirs, so each needs a file (a .gitkeep at least).
	RequiredDirs []string `json:"required_dirs"`
	DocsDir      string   `json:"docs_dir"`
	// DocsIndex is the root of reachability: every docs/**/*.md is reachable from it through links.
	DocsIndex string `json:"docs_index"`
	// LinkCheckedFiles are link-checked besides docs/**.
	LinkCheckedFiles []string `json:"link_checked_files"`
	// LegacyDir holds frozen pre-existing docs: exempt from the link check, reachable only through
	// <LegacyDir>/index.md, which must list every file in it. "" = none.
	LegacyDir    string      `json:"legacy_dir"`
	GeneratedDir string      `json:"generated_dir"`
	Generators   []Generator `json:"generators"`
}

// DefaultConfig is the layout from references/project-docs.md. A project declares its generated
// docs in Generators (its own copy) or through --config.
func DefaultConfig() Config {
	return Config{
		AgentsFile:     "AGENTS.md",
		AgentsMaxLines: 150,
		AgentsLinks:    []string{"docs/README.md", "ARCHITECTURE.md"},
		RequiredFiles: []string{
			"AGENTS.md",
			"CLAUDE.md",
			"ARCHITECTURE.md",
			"docs/README.md",
			"docs/design-docs/index.md",
			"docs/design-docs/core-beliefs.md",
			"docs/exec-plans/tech-debt-tracker.md",
			"docs/generated/README.md",
			"docs/product-specs/index.md",
			"docs/references/index.md",
			"docs/PLANS.md",
			"docs/QUALITY_SCORE.md",
			"docs/RELIABILITY.md",
			"docs/SECURITY.md",
		},
		RequiredDirs:     []string{"docs/exec-plans/active", "docs/exec-plans/completed"},
		DocsDir:          "docs",
		DocsIndex:        "docs/README.md",
		LinkCheckedFiles: []string{"AGENTS.md", "CLAUDE.md", "ARCHITECTURE.md"},
		LegacyDir:        "docs/legacy",
		GeneratedDir:     "docs/generated",
	}
}

// LoadConfig overlays the JSON file at path (same snake_case keys) on DefaultConfig.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}
