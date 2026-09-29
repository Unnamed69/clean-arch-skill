package checks

import (
	"fmt"
	"strings"
)

// CA-01 dependency-rule: source dependencies point inward along the layer map; interfaces and
// infrastructure are siblings that never import each other. main/cmd is exempt (rank -1, may
// import anything).
func CheckCA01(c *Ctx) []Finding {
	var findings []Finding
	for _, f := range c.Files() {
		if f.Ring == "__entrypoint__" || f.Ring == "__unregistered__" || f.Ring == "__ignored__" {
			continue
		}
		fromRank := c.RankOf(f.Ring)
		for _, imp := range f.Imports {
			ring := c.RingOfImport(imp.Path)
			if ring == "" || ring == "__unregistered__" || ring == "__ignored__" || ring == f.Ring {
				continue
			}
			if c.AreSiblings(f.Ring, ring) {
				findings = append(findings, Finding{
					RuleID: "CA-01", Name: "dependency-rule", Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("%s imports sibling ring %s (%s)", f.Ring, ring, imp.Path),
					Fix:    "declare a port in usecases/ports/ instead of importing the sibling ring directly",
					Symbol: imp.Path,
				})
				continue
			}
			toRank := c.RankOf(ring)
			if toRank > fromRank {
				findings = append(findings, Finding{
					RuleID: "CA-01", Name: "dependency-rule", Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("%s (rank %d) imports outer ring %s (rank %d): %s", f.Ring, fromRank, ring, toRank, imp.Path),
					Fix:    "declare a port in usecases/ports/ from the call site's needs (CA-04), implement it outward, inject it (CA-05)",
					Symbol: imp.Path,
				})
			}
		}
	}
	return findings
}

// CA-02 framework-free-core: domain and usecases import only stdlib, project rings, and an
// explicit allow-list (Config.ThirdPartyAllow).
func CheckCA02(c *Ctx) []Finding {
	var findings []Finding
	// Scope matches the Python/TS kits' mechanical check exactly: domain + usecases only. utils
	// is already covered more strictly by CA-03 (stdlib-only, no third-party at all), so CA-02
	// does not double-scope it — that would make the two rules co-fire on the same import.
	coreRings := map[string]bool{"domain": true, "usecases": true}
	for _, f := range c.Files() {
		if !coreRings[f.Ring] {
			continue
		}
		allow := allowListFor(c, f)
		for _, imp := range f.Imports {
			if IsStdlib(imp.Path) || c.IsProjectImport(imp.Path) {
				continue
			}
			if thirdPartyAllowed(allow, imp.Path) {
				continue
			}
			findings = append(findings, Finding{
				RuleID: "CA-02", Name: "framework-free-core", Path: f.Rel, Line: imp.Line,
				What:   fmt.Sprintf("%s imports third-party package %s (not allow-listed)", f.Ring, imp.Path),
				Fix:    "translate at the adapter; add to Config.ThirdPartyAllow with a reason if this must stay (RP-2)",
				Symbol: imp.Path,
			})
		}
	}
	return findings
}

// allowListFor returns the RP-2 allow-list entries in scope for f's ring — its own per-ring list
// (plus the finer-grained "infrastructure.repositories" key when f sits under RepositoriesDir),
// merged with the global everywhere list (RP-2 global; ThirdPartyAllowEverywhere). This is the
// ONE place every third-party check (CA-02, CA-03, CA-07) reads from, so a `--config` that
// replaces ThirdPartyAllow still keeps the everywhere list in force.
func allowListFor(c *Ctx, f *FileInfo) []ThirdPartyAllowEntry {
	var allow []ThirdPartyAllowEntry
	allow = append(allow, c.Config.ThirdPartyAllow[f.Ring]...)
	// infrastructure.repositories is a finer-grained key some configs use.
	if f.Ring == "infrastructure" && strings.HasPrefix(f.Rel, c.Config.SrcRoot+"/"+c.Config.RepositoriesDir+"/") {
		allow = append(allow, c.Config.ThirdPartyAllow["infrastructure.repositories"]...)
	}
	allow = append(allow, c.Config.ThirdPartyAllowEverywhere...)
	return allow
}

// thirdPartyAllowed reports whether importPath is covered by any entry in allow, matching by
// import-path PREFIX with a slash boundary: an entry "github.com/google/uuid" allows that exact
// path and any subpackage "github.com/google/uuid/...", but NOT a different package that merely
// shares the text prefix ("github.com/google/uuidx"). Applies to both the per-ring list and the
// everywhere list — see lang/go.md RP-2.
func thirdPartyAllowed(allow []ThirdPartyAllowEntry, importPath string) bool {
	for _, e := range allow {
		if importPath == e.Module || strings.HasPrefix(importPath, e.Module+"/") {
			return true
		}
	}
	return false
}

// CA-03 utils-at-the-bottom: utils is stdlib-only (plus the everywhere-allowed libraries, RP-2
// global — NOT the per-ring `utils` list, which stays empty by default), imports no project ring.
func CheckCA03(c *Ctx) []Finding {
	var findings []Finding
	allow := c.Config.ThirdPartyAllowEverywhere
	for _, f := range c.FilesInRing("utils") {
		for _, imp := range f.Imports {
			if IsStdlib(imp.Path) || thirdPartyAllowed(allow, imp.Path) {
				continue
			}
			findings = append(findings, Finding{
				RuleID: "CA-03", Name: "utils-at-the-bottom", Path: f.Rel, Line: imp.Line,
				What:   fmt.Sprintf("utils imports %s", imp.Path),
				Fix:    "move the pure generic helper down, or move the caller's need up out of utils",
				Symbol: imp.Path,
			})
		}
	}
	return findings
}

// CA-04 ports-owned-inward (mechanical subset): usecases never imports infrastructure directly.
// This is a strict subset of CA-01 (usecases rank 2 < infrastructure rank 3), kept as its own
// rule id for parity with the Python/TS kits and rules.md's own framing ("import-contract covers
// this via CA-01; port-as-parameter-type and DTO mapping stay review-only").
func CheckCA04(c *Ctx) []Finding {
	var findings []Finding
	for _, f := range c.FilesInRing("usecases") {
		for _, imp := range f.Imports {
			if c.RingOfImport(imp.Path) == "infrastructure" {
				findings = append(findings, Finding{
					RuleID: "CA-04", Name: "ports-owned-inward", Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("usecases imports infrastructure directly: %s", imp.Path),
					Fix:    "reach the outside world only through a port declared in usecases/ports",
					Symbol: imp.Path,
				})
			}
		}
	}
	return findings
}

// CA-07 providers-and-repositories: repositories import no settings package, no third-party
// driver directly (only stdlib + project + an allow-list), and no sibling repository — a file
// under <RepositoriesDir>/<a>/ importing <RepositoriesDir>/<b>/... (b != a). The RepositoriesDir
// root package is shared, neither side of a sibling pair.
func CheckCA07(c *Ctx) []Finding {
	var findings []Finding
	repoPrefix := c.Config.SrcRoot + "/" + c.Config.RepositoriesDir + "/"
	settingsPkg := c.ModulePath + "/" + c.Config.SettingsPackage
	for _, f := range c.Files() {
		if f.Ring != "infrastructure" || !strings.HasPrefix(f.Rel, repoPrefix) {
			continue
		}
		allow := allowListFor(c, f)
		own := repositoryOf(strings.TrimPrefix(f.Rel, repoPrefix))
		for _, imp := range f.Imports {
			if sibling, ok := siblingRepositoryImport(c, own, imp.Path); ok {
				findings = append(findings, Finding{
					RuleID: "CA-07", Name: "providers-and-repositories", Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("repository `%s` imports sibling repository `%s`", own, sibling),
					Fix:    "needing another store's capability → a narrow interface owned by the consumer, satisfied structurally by the concrete repository, wired in bootstrap",
					Symbol: imp.Path,
				})
				continue
			}
			if imp.Path == settingsPkg {
				findings = append(findings, Finding{
					RuleID: "CA-07", Name: "providers-and-repositories", Path: f.Rel, Line: imp.Line,
					What:   "repository imports the settings package directly",
					Fix:    "repositories import no settings; take config through the provider",
					Symbol: imp.Path,
				})
				continue
			}
			if IsStdlib(imp.Path) || c.IsProjectImport(imp.Path) || thirdPartyAllowed(allow, imp.Path) {
				continue
			}
			findings = append(findings, Finding{
				RuleID: "CA-07", Name: "providers-and-repositories", Path: f.Rel, Line: imp.Line,
				What:   fmt.Sprintf("repository imports third-party package %s directly", imp.Path),
				Fix:    "repositories implement ports over providers; the provider owns the SDK/driver import",
				Symbol: imp.Path,
			})
		}
	}
	return findings
}

// repositoryOf returns the repository a path under RepositoriesDir belongs to — its first
// directory segment — or "" for a file or package at the RepositoriesDir root, which is shared
// by every repository and never counts as a sibling.
func repositoryOf(relUnderRepositories string) string {
	dir, _, found := strings.Cut(relUnderRepositories, "/")
	if !found {
		return ""
	}
	return dir
}

// siblingRepositoryImport reports the repository importPath lands in when it is a repository
// other than own (both non-empty).
func siblingRepositoryImport(c *Ctx, own, importPath string) (string, bool) {
	if own == "" {
		return "", false
	}
	reposPkg := c.ModulePath + "/" + c.Config.SrcRoot + "/" + c.Config.RepositoriesDir + "/"
	if !strings.HasPrefix(importPath, reposPkg) {
		return "", false
	}
	target := repositoryOf(strings.TrimPrefix(importPath, reposPkg) + "/")
	if target == "" || target == own {
		return "", false
	}
	return target, true
}

// CA-08 config-as-values: the settings package is forbidden for every ring except providers,
// bootstrap, and the entry point (cmd).
func CheckCA08(c *Ctx) []Finding {
	var findings []Finding
	settingsPkg := c.ModulePath + "/" + c.Config.SettingsPackage
	settingsFileRel := c.Config.SettingsPackage + "/settings.go"
	providersPrefix := c.Config.SrcRoot + "/" + c.Config.ProvidersDir + "/"
	allowedRings := map[string]bool{}
	for _, r := range c.Config.SettingsAllowedRings {
		allowedRings[r] = true
	}
	for _, f := range c.Files() {
		if f.Rel == settingsFileRel {
			continue
		}
		allowed := f.Ring == "__entrypoint__" || allowedRings[f.Ring] ||
			(f.Ring == "infrastructure" && strings.HasPrefix(f.Rel, providersPrefix))
		if allowed {
			continue
		}
		for _, imp := range f.Imports {
			if imp.Path == settingsPkg {
				findings = append(findings, Finding{
					RuleID: "CA-08", Name: "config-as-values", Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("imports the settings package %s outside providers/bootstrap/cmd", imp.Path),
					Fix:    "pass an immutable config value from usecases instead",
					Symbol: imp.Path,
				})
			}
		}
	}
	return findings
}

// CA-21 adapters-take-data-not-policy: infrastructure files (providers and repositories)
// import from usecases only the contract — ports, dto, errors, config — never an interactor or a
// policy module. The interactor computes WHAT to ask; the adapter decides only HOW to ask its
// backend. Scope is every infrastructure file: CA-22 keeps anything but providers, repositories,
// mechanism dirs, generated code and the settings module out of infrastructure/, and triggers that call an
// interactor inward live in interfaces/<trigger>/.
func CheckCA21(c *Ctx) []Finding {
	var findings []Finding
	allowed := []string{
		c.ModulePath + "/" + c.Config.SrcRoot + "/" + c.Config.PortsDir,
		c.ModulePath + "/" + c.Config.SrcRoot + "/" + c.Config.DtoDir,
		c.ModulePath + "/" + c.Config.SrcRoot + "/" + c.Config.ErrorsDir,
		c.ModulePath + "/" + c.Config.SrcRoot + "/" + c.Config.ConfigDir,
	}
	for _, f := range c.Files() {
		if f.Ring != "infrastructure" {
			continue
		}
		for _, imp := range f.Imports {
			if c.RingOfImport(imp.Path) != "usecases" {
				continue
			}
			if usecasesContractImport(allowed, imp.Path) {
				continue
			}
			findings = append(findings, Finding{
				RuleID: "CA-21", Name: "adapters-take-data-not-policy", Path: f.Rel, Line: imp.Line,
				What:   fmt.Sprintf("adapter imports usecases policy/interactor module: %s", imp.Path),
				Fix:    "pass the computed inputs as a named record through the port; the interactor decides WHAT",
				Symbol: imp.Path,
			})
		}
	}
	return findings
}

// usecasesContractImport reports whether importPath is one of the contract sub-packages
// (ports/dto/errors/config) or a nested path under one of them.
func usecasesContractImport(allowed []string, importPath string) bool {
	for _, a := range allowed {
		if importPath == a || strings.HasPrefix(importPath, a+"/") {
			return true
		}
	}
	return false
}

// CA-16 handlers-take-interactors: interfaces/http/handlers never imports usecases/ports
// directly (indirect via an interactor is the design and is allowed).
func CheckCA16(c *Ctx) []Finding {
	var findings []Finding
	portsPkg := c.ModulePath + "/" + c.Config.SrcRoot + "/" + c.Config.PortsDir
	for _, f := range c.FilesInRing("interfaces") {
		for _, imp := range f.Imports {
			if imp.Path == portsPkg || strings.HasPrefix(imp.Path, portsPkg+"/") {
				findings = append(findings, Finding{
					RuleID: "CA-16", Name: "handlers-take-interactors", Path: f.Rel, Line: imp.Line,
					What:   fmt.Sprintf("handler imports a port directly: %s", imp.Path),
					Fix:    "depend on the interactor (use case); add the missing interactor method instead",
					Symbol: imp.Path,
				})
			}
		}
	}
	return findings
}
