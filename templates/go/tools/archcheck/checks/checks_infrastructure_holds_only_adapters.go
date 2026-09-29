package checks

import (
	"path"
	"strings"
)

// CA-22 infrastructure-holds-only-adapters: every hand-written file under the infrastructure ring
// lives under ProvidersDir, RepositoriesDir, a GeneratedDir or a MechanismDir, or is the settings module
// (SettingsPackage's settings.go, or any file of SettingsPackage when it is its own sub-package).
// A loose file anywhere else sits outside every import contract (CA-07, CA-21 scope by these
// directories), so it is where a trigger or a provider-imports-repository shortcut hides.
// Mechanism-dir entry validation, the mechanism import tripwire and the provider→mechanism ban
// live in checks_infrastructure_mechanism_dirs.go.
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
	// Only VALID mechanism entries widen the placement: an entry like "infrastructure" must not
	// switch the loose-file check off.
	mechs, findings := validMechanismDirs(c, infra.Path)
	for _, m := range mechs {
		allowedPrefixes = append(allowedPrefixes, c.Config.SrcRoot+"/"+m+"/")
	}
	settingsFileRel := c.Config.SettingsPackage + "/settings.go"
	settingsIsSubPackage := c.Config.SettingsPackage != "" && c.Config.SettingsPackage != infraRel

	findings = append(findings, mechanismFindings(c, mechs)...)
	findings = append(findings, providerMechanismFindings(c, mechs)...)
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
			RuleID: "CA-22", Name: ca22Name, Path: f.Rel, Line: 1,
			What:   "hand-written file under infrastructure/ outside providers/, repositories/, generated dirs, declared mechanism dirs and the settings module",
			Fix:    "move it: lifecycle/SDK → providers/, implements a port over a provider → repositories/, triggers a use case → interfaces/<trigger>/, tech-agnostic machinery shared by repositories → a declared mechanism dir (`MechanismDirs`); an adapter needing another store's capability → a narrow interface owned by the consumer, satisfied structurally by the concrete repository, wired in bootstrap — never an import of it",
			Symbol: f.Rel,
		})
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
