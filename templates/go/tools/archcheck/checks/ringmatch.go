package checks

import (
	"os"
	"path/filepath"
	"strings"
)

// ringOfRel returns the ring name for a repo-root-relative path, "__entrypoint__" for a file
// under Config.CmdDir, or "__unregistered__" for a top-level dir under SrcRoot that matches no
// ring and is not ignored.
func (c *Ctx) ringOfRel(rel string) string {
	if c.Config.CmdDir != "" && (rel == c.Config.CmdDir || strings.HasPrefix(rel, c.Config.CmdDir+"/")) {
		return "__entrypoint__"
	}
	prefix := c.Config.SrcRoot + "/"
	if !strings.HasPrefix(rel, prefix) {
		return "__unregistered__"
	}
	relToSrc := strings.TrimPrefix(rel, prefix)
	top := strings.SplitN(relToSrc, "/", 2)[0]
	for _, ignored := range c.Config.IgnoredTopDirs {
		if top == ignored {
			return "__ignored__"
		}
	}
	for name, cfg := range c.Config.ArchRings {
		if top == strings.SplitN(cfg.Path, "/", 2)[0] {
			return name
		}
	}
	return "__unregistered__"
}

// RingOfImport returns the ring name for a DOTTED import path belonging to this module, or ""
// when it is not a project import at all (stdlib or third-party).
func (c *Ctx) RingOfImport(importPath string) string {
	prefix := c.ModulePath + "/" + c.Config.SrcRoot + "/"
	if !strings.HasPrefix(importPath, prefix) {
		if importPath == c.ModulePath+"/"+c.Config.SrcRoot {
			return "__unregistered__"
		}
		return ""
	}
	rest := strings.TrimPrefix(importPath, prefix)
	top := strings.SplitN(rest, "/", 2)[0]
	for _, ignored := range c.Config.IgnoredTopDirs {
		if top == ignored {
			return "__ignored__"
		}
	}
	for name, cfg := range c.Config.ArchRings {
		if top == strings.SplitN(cfg.Path, "/", 2)[0] {
			return name
		}
	}
	return "__unregistered__"
}

// IsStdlibOrThirdParty reports whether importPath is NOT a project import (no dot in the first
// path segment is the standard heuristic Go tooling uses for "stdlib"; anything else with a dot
// but not under this module is third-party).
func (c *Ctx) IsProjectImport(importPath string) bool {
	return strings.HasPrefix(importPath, c.ModulePath+"/") || importPath == c.ModulePath
}

func IsStdlib(importPath string) bool {
	first := strings.SplitN(importPath, "/", 2)[0]
	return !strings.Contains(first, ".")
}

// Files returns every parsed hand-written file, sorted by path.
func (c *Ctx) Files() []*FileInfo { return c.files }

// FilesInRing returns every parsed file whose Ring == name.
func (c *Ctx) FilesInRing(name string) []*FileInfo {
	var out []*FileInfo
	for _, f := range c.files {
		if f.Ring == name {
			out = append(out, f)
		}
	}
	return out
}

// FilesUnderRel returns every parsed file whose Rel starts with SrcRoot/relPrefix.
func (c *Ctx) FilesUnderRel(relPrefix string) []*FileInfo {
	full := c.Config.SrcRoot + "/" + relPrefix + "/"
	var out []*FileInfo
	for _, f := range c.files {
		if strings.HasPrefix(f.Rel+"/", full) {
			out = append(out, f)
		}
	}
	return out
}

// HasAnyRing reports whether the target looks layered at all. Layered only when >=2 ring top
// dirs are present under SrcRoot, or exactly 1 is present AND the wiring module already exists
// on disk — otherwise a lone `internal/utils/` (plus unrelated dirs) would be misread as layered.
// Mirrors the Python/TS kits' `hasAnyRing`/`_has_any_ring` (Part A of this skill's fix).
func (c *Ctx) HasAnyRing() bool {
	absSrc := filepath.Join(c.RepoRoot, c.Config.SrcRoot)
	entries, err := os.ReadDir(absSrc)
	if err != nil {
		return false
	}
	ringTops := map[string]bool{}
	for _, cfg := range c.Config.ArchRings {
		ringTops[strings.SplitN(cfg.Path, "/", 2)[0]] = true
	}
	matched := 0
	for _, e := range entries {
		if e.IsDir() && ringTops[e.Name()] {
			matched++
		}
	}
	if matched >= 2 {
		return true
	}
	if matched == 1 {
		if _, err := os.Stat(filepath.Join(c.RepoRoot, c.Config.WiringModule)); err == nil {
			return true
		}
	}
	return false
}

// RankOf returns a ring's rank, or -1 for an unregistered/entrypoint pseudo-ring (main/cmd always
// outranks everything and may import anything).
func (c *Ctx) RankOf(ring string) int {
	if cfg, ok := c.Config.ArchRings[ring]; ok {
		return cfg.Rank
	}
	return -1
}

// AreSiblings reports whether a and b are declared as siblings (CA-01: neither may import the
// other) in Config.SiblingRings.
func (c *Ctx) AreSiblings(a, b string) bool {
	for _, pair := range c.Config.SiblingRings {
		has := func(x string) bool {
			for _, p := range pair {
				if p == x {
					return true
				}
			}
			return false
		}
		if has(a) && has(b) && a != b {
			return true
		}
	}
	return false
}
