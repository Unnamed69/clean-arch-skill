package checks

import (
	"fmt"
	"path"
	"strings"
)

// CA-22 infrastructure-holds-only-adapters: every hand-written file under the infrastructure ring
// lives under ProvidersDir, RepositoriesDir, a GeneratedDir or a MechanismDir, or is the settings module
// (SettingsPackage's settings.go, or any file of SettingsPackage when it is its own sub-package).
// A loose file anywhere else sits outside every import contract (CA-07, CA-21 scope by these
// directories), so it is where a trigger or a provider-imports-repository shortcut hides.
func CheckCA22(c *Ctx) []Finding {
	infra, ok := c.Config.ArchRings["infrastructure"]
	if !ok {
		return nil
	}
	infraRel := c.Config.SrcRoot + "/" + infra.Path
	allowedPrefixes := []string{
		c.Config.SrcRoot + "/" + c.Config.ProvidersDir + "/",
		c.Config.SrcRoot + "/" + c.Config.RepositoriesDir + "/",
	}
	for _, g := range c.Config.GeneratedDirs {
		allowedPrefixes = append(allowedPrefixes, c.Config.SrcRoot+"/"+g+"/")
	}
	for _, m := range c.Config.MechanismDirs {
		allowedPrefixes = append(allowedPrefixes, c.Config.SrcRoot+"/"+strings.TrimSuffix(m, "/")+"/")
	}
	settingsFileRel := c.Config.SettingsPackage + "/settings.go"
	settingsIsSubPackage := c.Config.SettingsPackage != "" && c.Config.SettingsPackage != infraRel

	findings := mechanismFindings(c)
	for _, f := range c.FilesInRing("infrastructure") {
		if f.Rel == settingsFileRel {
			continue
		}
		if settingsIsSubPackage && path.Dir(f.Rel) == c.Config.SettingsPackage {
			continue
		}
		if hasAnyPrefix(f.Rel, allowedPrefixes) {
			continue
		}
		findings = append(findings, Finding{
			RuleID: "CA-22", Name: "infrastructure-holds-only-adapters", Path: f.Rel, Line: 1,
			What:   "hand-written file under infrastructure/ outside providers/, repositories/, generated dirs and the settings module",
			Fix:    "move it: lifecycle/SDK → providers/, implements a port over a provider → repositories/, triggers a use case → interfaces/<trigger>/",
			Symbol: f.Rel,
		})
	}
	return findings
}

// mechanismFindings is the tripwire that pays for the MechanismDirs widening: a declared dir that
// matches no file fails (a moved dir must not pass empty), and a file in one may import no project
// package outside utils/ or its own dir.
func mechanismFindings(c *Ctx) []Finding {
	var findings []Finding
	for _, declared := range c.Config.MechanismDirs {
		mech := strings.TrimSuffix(declared, "/")
		ownPkg := c.ModulePath + "/" + c.Config.SrcRoot + "/" + mech
		files := c.FilesUnderRel(mech)
		if len(files) == 0 {
			findings = append(findings, Finding{
				RuleID: "CA-22", Name: "infrastructure-holds-only-adapters", Path: c.Config.SrcRoot + "/" + mech, Line: 0,
				What:   fmt.Sprintf("mechanism dir `%s` matches no source file", mech),
				Fix:    "fix the MechanismDirs entry if the dir moved, or delete it",
				Symbol: mech,
			})
		}
		for _, f := range files {
			for _, imp := range f.Imports {
				if !c.IsProjectImport(imp.Path) || c.RingOfImport(imp.Path) == "utils" {
					continue
				}
				if imp.Path == ownPkg || strings.HasPrefix(imp.Path, ownPkg+"/") {
					continue
				}
				findings = append(findings, Finding{
					RuleID: "CA-22", Name: "infrastructure-holds-only-adapters", Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("mechanism dir `%s` imports `%s`; a mechanism knows no store, entity or port", mech, imp.Path),
					Fix:    "move the store/entity/port knowledge into an adapter under repositories/ or providers/ that composes the mechanism",
					Symbol: imp.Path,
				})
			}
		}
	}
	return findings
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
