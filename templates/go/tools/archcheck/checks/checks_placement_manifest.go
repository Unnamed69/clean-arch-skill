package checks

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"strings"
)

// CA-23 placement-manifest (N/A unless Config.Placements is set): every hand-written file under
// SrcRoot matches exactly one declared placement (first match wins). Import contracts only police
// the folders they name and nothing checks names, so a misplaced or misnamed type passes every
// other gate; the manifest closes the world.
//
// Sub-checks: (a) a file matching no placement; (b) an exported top-level type whose name does not
// fullmatch its placement's TypeNames; (c) any top-level type ending in a BannedTypeSuffixes entry;
// (d) a placement matching no file. Generated dirs and _test.go files are excluded at load.
func CheckCA23(c *Ctx) []Finding {
	placements := c.Config.Placements
	if len(placements) == 0 {
		return nil
	}
	namePatterns := make([]*regexp.Regexp, len(placements))
	for i, p := range placements {
		if p.TypeNames != "" {
			namePatterns[i] = regexp.MustCompile(`^(?:` + p.TypeNames + `)$`)
		}
	}
	used := make([]bool, len(placements))
	srcPrefix := c.Config.SrcRoot + "/"

	var findings []Finding
	for _, f := range c.Files() {
		if !strings.HasPrefix(f.Rel, srcPrefix) {
			continue
		}
		relToSrc := strings.TrimPrefix(f.Rel, srcPrefix)
		idx := -1
		for i, p := range placements {
			if GlobMatch(p.Glob, relToSrc) {
				idx = i
				break
			}
		}
		if idx < 0 {
			findings = append(findings, Finding{
				RuleID: "CA-23", Name: "placement-manifest", Path: f.Rel, Line: 1,
				What:   "file matches no declared placement",
				Fix:    "no placement matches — find the row in the project's placement table; if none fits, STOP and ask. Never add a broad pattern to make this pass",
				Symbol: f.Rel,
			})
		} else {
			used[idx] = true
		}
		for _, spec := range topLevelTypeSpecs(f.File) {
			name := spec.Name.Name
			line := c.FSet.Position(spec.Pos()).Line
			if idx >= 0 && namePatterns[idx] != nil && ast.IsExported(name) && !namePatterns[idx].MatchString(name) {
				findings = append(findings, Finding{
					RuleID: "CA-23", Name: "placement-manifest", Path: f.Rel, Line: line,
					What:   fmt.Sprintf("type %s does not match placement %q (%s) name pattern %q", name, placements[idx].Glob, placements[idx].Role, placements[idx].TypeNames),
					Fix:    "rename it or move it to the directory its role belongs in",
					Symbol: name,
				})
			}
			for _, suffix := range c.Config.BannedTypeSuffixes {
				if suffix != "" && strings.HasSuffix(name, suffix) {
					findings = append(findings, Finding{
						RuleID: "CA-23", Name: "placement-manifest", Path: f.Rel, Line: line,
						What:   fmt.Sprintf("type %s ends in banned suffix %q", name, suffix),
						Fix:    "a loop that fires a use case is a *Timer/*Consumer in interfaces/<trigger>/",
						Symbol: name,
					})
					break
				}
			}
		}
	}
	for i, p := range placements {
		if used[i] {
			continue
		}
		findings = append(findings, Finding{
			RuleID: "CA-23", Name: "placement-manifest", Path: srcPrefix + p.Glob, Line: 0,
			What:   fmt.Sprintf("placement %q (%s) matches no file", p.Glob, p.Role),
			Fix:    "delete the dead placement",
			Symbol: "placement:" + p.Glob,
		})
	}
	return findings
}

// topLevelTypeSpecs returns every package-level type declaration (structs, interfaces, aliases,
// named types), exported or not.
func topLevelTypeSpecs(f *ast.File) []*ast.TypeSpec {
	var out []*ast.TypeSpec
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.TYPE {
			continue
		}
		for _, s := range gd.Specs {
			if ts, ok := s.(*ast.TypeSpec); ok {
				out = append(out, ts)
			}
		}
	}
	return out
}

// GlobMatch matches a slash-separated path against a glob where `*`, `?` and `[...]` never cross
// `/` (path.Match per segment) and a whole `**` segment matches zero or more segments.
func GlobMatch(glob, rel string) bool {
	return globSegments(strings.Split(glob, "/"), strings.Split(rel, "/"))
}

func globSegments(pat, segs []string) bool {
	if len(pat) == 0 {
		return len(segs) == 0
	}
	if pat[0] == "**" {
		for i := 0; i <= len(segs); i++ {
			if globSegments(pat[1:], segs[i:]) {
				return true
			}
		}
		return false
	}
	if len(segs) == 0 {
		return false
	}
	ok, err := path.Match(pat[0], segs[0])
	if err != nil || !ok {
		return false
	}
	return globSegments(pat[1:], segs[1:])
}
