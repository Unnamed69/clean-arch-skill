package checks

import (
	"fmt"
	"go/ast"
	"regexp"
	"strings"
)

func CheckCA09(c *Ctx) []Finding {
	patterns := make([]*regexp.Regexp, len(c.Config.ServiceLocatorPatterns))
	for i, p := range c.Config.ServiceLocatorPatterns {
		patterns[i] = regexp.MustCompile(p)
	}
	var findings []Finding
	for _, f := range c.Files() {
		for i, line := range f.Lines {
			for _, p := range patterns {
				if p.MatchString(line) {
					findings = append(findings, Finding{
						RuleID: "CA-09", Name: "no-service-locator", Path: f.Rel, Line: i + 1,
						What:   fmt.Sprintf("service-locator shape: %s", strings.TrimSpace(line)),
						Fix:    "build the component with its collaborators through the constructor instead",
						Symbol: f.Rel,
						Review: contextWithValueRe.MatchString(line),
					})
				}
			}
		}
	}
	return DedupeFindings(findings)
}

// CA-10 fail-loud-boot (Go form): a build-tag stub file under internal/ (a fake implementation
// swapped in when a tag is absent) is REVIEW, not FAIL — Go's compiler already makes a missing
// module a build error, so the remaining risk is a DELIBERATE degraded-mode stub, which needs a
// human to judge whether the product specified it. `recover()` used to swallow a boot error in
// bootstrap/ is a FAIL.
func CheckCA10(c *Ctx) []Finding {
	var findings []Finding
	for _, f := range c.Files() {
		if hasNegativeBuildTag(f) {
			findings = append(findings, Finding{
				RuleID: "CA-10", Name: "fail-loud-boot", Path: f.Rel, Line: 1,
				What:   "build-tag stub (a negated //go:build constraint) provides a fake implementation",
				Fix:    "delete the guard in the same change that lands the real module (confirm this isn't a specified degraded mode)",
				Symbol: "build-tag-stub",
				Review: true,
			})
		}
		if f.Ring != "bootstrap" {
			continue
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if ident, ok := call.Fun.(*ast.Ident); ok && ident.Name == "recover" {
				pos := c.FSet.Position(call.Pos())
				findings = append(findings, Finding{
					RuleID: "CA-10", Name: "fail-loud-boot", Path: f.Rel, Line: pos.Line,
					What:   "recover() swallows a boot error in bootstrap/",
					Fix:    "let it panic/exit; validate required config before constructing anything (CA-15)",
					Symbol: "recover",
				})
			}
			return true
		})
	}
	return findings
}

func hasNegativeBuildTag(f *FileInfo) bool {
	for _, cg := range f.File.Comments {
		if f.File.Package.IsValid() && cg.Pos() >= f.File.Package {
			break
		}
		for _, cm := range cg.List {
			if strings.HasPrefix(cm.Text, "//go:build") && strings.Contains(cm.Text, "!") {
				return true
			}
		}
	}
	return false
}

// CA-11 named-port-shapes (Go form): every method on an interface declared in usecases/ports
// returns at most (T, error), T, or error — more than one non-error result fails.
