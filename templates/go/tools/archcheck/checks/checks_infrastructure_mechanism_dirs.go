package checks

import (
	"fmt"
	"path"
	"strings"
)

const ca22Name = "infrastructure-holds-only-adapters"

// validMechanismDirs returns the MechanismDirs entries CA-22 honours (trailing slash trimmed) and
// one line-0 config finding per rejected entry. An entry is valid when it is clean, strictly under
// the infrastructure ring path, not a duplicate, and disjoint from (neither equal to, containing,
// nor contained by) ProvidersDir, RepositoriesDir, every generated dir and the settings module.
func validMechanismDirs(c *Ctx, infraPath string) ([]string, []Finding) {
	infraPath = strings.TrimSuffix(infraPath, "/")
	srcPrefix := c.Config.SrcRoot + "/"
	reserved := []string{c.Config.ProvidersDir, c.Config.RepositoriesDir}
	reserved = append(reserved, c.Config.GeneratedDirs...)
	if c.Config.SettingsPackage != "" {
		reserved = append(reserved, strings.TrimPrefix(c.Config.SettingsPackage+"/settings.go", srcPrefix))
		if c.Config.SettingsPackage != srcPrefix+infraPath {
			reserved = append(reserved, strings.TrimPrefix(c.Config.SettingsPackage, srcPrefix))
		}
	}
	var valid []string
	var findings []Finding
	seen := map[string]bool{}
	for _, declared := range c.Config.MechanismDirs {
		mech := strings.TrimSuffix(declared, "/")
		ok := mech != "" && path.Clean(mech) == mech && strings.HasPrefix(mech, infraPath+"/") && !seen[mech]
		for _, r := range reserved {
			if ok && pathsOverlap(mech, strings.TrimSuffix(r, "/")) {
				ok = false
			}
		}
		seen[mech] = true
		if ok {
			valid = append(valid, mech)
			continue
		}
		findings = append(findings, Finding{
			RuleID: "CA-22", Name: ca22Name, Path: srcPrefix + mech, Line: 0,
			What:   fmt.Sprintf("mechanism dir `%s` must be a sub-dir of infrastructure/ disjoint from providers/, repositories/ and generated dirs", mech),
			Fix:    "declare each MechanismDirs entry once, strictly under the infrastructure ring, overlapping no providers/, repositories/, generated dir or settings module",
			Symbol: mech,
		})
	}
	return valid, findings
}

// pathsOverlap reports whether a and b are equal or one contains the other (slash boundary).
func pathsOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// mechanismFindings is the tripwire that pays for the MechanismDirs widening: a declared dir that
// matches no file fails (a moved dir must not pass empty), and a file in one imports only stdlib,
// the everywhere-allowed libraries, utils/ and its own dir.
func mechanismFindings(c *Ctx, mechs []string) []Finding {
	var findings []Finding
	for _, mech := range mechs {
		ownPkg := c.ModulePath + "/" + c.Config.SrcRoot + "/" + mech
		files := c.FilesUnderRel(mech)
		if len(files) == 0 {
			findings = append(findings, Finding{
				RuleID: "CA-22", Name: ca22Name, Path: c.Config.SrcRoot + "/" + mech, Line: 0,
				What:   fmt.Sprintf("mechanism dir `%s` matches no source file", mech),
				Fix:    "fix the MechanismDirs entry if the dir moved, or delete it",
				Symbol: mech,
			})
		}
		for _, f := range files {
			for _, imp := range f.Imports {
				// Project check first: a module path without a dot (e.g. "fixture") would pass IsStdlib.
				if !c.IsProjectImport(imp.Path) {
					if IsStdlib(imp.Path) || thirdPartyAllowed(c.Config.ThirdPartyAllowEverywhere, imp.Path) {
						continue
					}
					findings = append(findings, Finding{
						RuleID: "CA-22", Name: ca22Name, Path: f.Rel, Line: imp.Line,
						What:   fmt.Sprintf("mechanism dir `%s` imports third-party `%s`; a mechanism is stdlib-only", mech, imp.Path),
						Fix:    "move the SDK/driver use into a provider and the store knowledge into a repository that composes the mechanism",
						Symbol: imp.Path,
					})
					continue
				}
				if c.RingOfImport(imp.Path) == "utils" || imp.Path == ownPkg || strings.HasPrefix(imp.Path, ownPkg+"/") {
					continue
				}
				findings = append(findings, Finding{
					RuleID: "CA-22", Name: ca22Name, Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("mechanism dir `%s` imports `%s`; a mechanism knows no store, entity or port", mech, imp.Path),
					Fix:    "move the store/entity/port knowledge into a repository under repositories/ that composes the mechanism",
					Symbol: imp.Path,
				})
			}
		}
	}
	return findings
}

// providerMechanismFindings: only repositories compose a mechanism. A file under ProvidersDir
// importing a declared mechanism package fails; bootstrap may import it to wire it. Generated
// dirs are never loaded, so they cannot reach here.
func providerMechanismFindings(c *Ctx, mechs []string) []Finding {
	var findings []Finding
	providerPrefix := c.Config.SrcRoot + "/" + c.Config.ProvidersDir + "/"
	for _, f := range c.Files() {
		if !strings.HasPrefix(f.Rel, providerPrefix) {
			continue
		}
		for _, imp := range f.Imports {
			for _, mech := range mechs {
				pkg := c.ModulePath + "/" + c.Config.SrcRoot + "/" + mech
				if imp.Path != pkg && !strings.HasPrefix(imp.Path, pkg+"/") {
					continue
				}
				findings = append(findings, Finding{
					RuleID: "CA-22", Name: ca22Name, Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("provider imports mechanism `%s`; only repositories compose a mechanism", mech),
					Fix:    "compose the mechanism in a repository under repositories/, wired in bootstrap; the provider owns lifecycle/SDK only",
					Symbol: imp.Path,
				})
			}
		}
	}
	return findings
}
