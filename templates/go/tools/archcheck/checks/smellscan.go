package checks

import (
	"fmt"
	"go/ast"
	"regexp"
	"strings"
)

// Unlayered mode — no ring directories at all (Ctx.HasAnyRing() == false): run a smell scan
// instead of the mechanical/layered pipeline (SKILL.md §audit, references/refactor-playbook.md
// step 1). Mirrors the Python kit's `_smell_scan` / TS kit's `smellScan`: reuses whichever
// mechanical checks are already unscoped (CA-05, CA-09, CA-10), and runs a widened, UNSCOPED
// version of the ring-scoped ones (CA-06, CA-08, CA-12, CA-17) since there is no ring to scope to
// yet.

var ioHintRe = regexp.MustCompile(
	`\b(os\.Open|os\.Getenv|os\.LookupEnv|os\.Environ|http\.Get|http\.Post|http\.NewRequest|` +
		`sql\.Open|net\.Dial|exec\.Command|os\.ReadFile)\b`,
)

func SmellScan(c *Ctx) []Finding {
	var findings []Finding

	findings = append(findings, CheckCA05(c)...)
	findings = append(findings, CheckCA09(c)...)
	findings = append(findings, CheckCA10(c)...)
	findings = append(findings, scanAnonInterfaceFallback(c, c.Files())...)
	findings = append(findings, scanInfiniteLoopsAndTickers(c, c.Files())...)
	findings = append(findings, scanFreeFunctionsThatLookLikeIO(c)...)
	findings = append(findings, scanEnvReadsAnywhere(c)...)

	return DedupeFindings(findings)
}

// scanFreeFunctionsThatLookLikeIO is CA-06's shape, widened for smell-scan: a plain "no free
// functions outside utils" scan would flag nearly every function in a repo with no ring
// structure at all — not informative. Narrowed to package-level funcs whose body LOOKS like it
// does I/O (mirrors the Python kit's `_IO_HINTS` heuristic).
func scanFreeFunctionsThatLookLikeIO(c *Ctx) []Finding {
	var findings []Finding
	for _, f := range c.Files() {
		for _, decl := range f.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil {
				continue
			}
			if fn.Name.Name == "main" || constructorNameRe.MatchString(fn.Name.Name) || fn.Name.Name == "init" {
				continue
			}
			start := c.FSet.Position(fn.Body.Pos()).Line
			end := c.FSet.Position(fn.Body.End()).Line
			if start < 1 || end > len(f.Lines) || start > end {
				continue
			}
			body := strings.Join(f.Lines[start-1:end], "\n")
			if ioHintRe.MatchString(body) {
				pos := c.FSet.Position(fn.Pos())
				findings = append(findings, Finding{
					RuleID: "CA-06", Name: "no-free-functions", Path: f.Rel, Line: pos.Line,
					What:   fmt.Sprintf("package-level func %s appears to do I/O", fn.Name.Name),
					Fix:    "fold into a struct as a method; the struct's constructor takes its collaborators",
					Symbol: fn.Name.Name,
				})
			}
		}
	}
	return findings
}

// scanEnvReadsAnywhere is CA-08's shape, widened for smell-scan: there is no providers/bootstrap
// ring yet to scope "outside" against, so every os.Getenv/os.LookupEnv/os.Environ call anywhere
// is reported (mirrors the Python kit's unscoped os.environ scan).
func scanEnvReadsAnywhere(c *Ctx) []Finding {
	var findings []Finding
	for _, f := range c.Files() {
		ast.Inspect(f.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := sel.X.(*ast.Ident)
			if !ok || x.Name != "os" {
				return true
			}
			if sel.Sel.Name != "Getenv" && sel.Sel.Name != "LookupEnv" && sel.Sel.Name != "Environ" {
				return true
			}
			pos := c.FSet.Position(call.Pos())
			findings = append(findings, Finding{
				RuleID: "CA-08", Name: "config-as-values", Path: f.Rel, Line: pos.Line,
				What:   f.LineText(pos.Line),
				Fix:    "consolidate env reads into one settings type read at the entry point",
				Symbol: f.Rel,
			})
			return true
		})
	}
	return findings
}
