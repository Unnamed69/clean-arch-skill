package checks

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strings"
)

func CheckCA17(c *Ctx) []Finding {
	return scanInfiniteLoopsAndTickers(c, c.FilesInRing("usecases"))
}

// scanInfiniteLoopsAndTickers is CA-17's core AST shape, factored out so the unlayered smell
// scan (smellscan.go) can run it UNSCOPED.
func scanInfiniteLoopsAndTickers(c *Ctx, files []*FileInfo) []Finding {
	var findings []Finding
	for _, f := range files {
		ast.Inspect(f.File, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.ForStmt:
				if node.Cond != nil || node.Init != nil || node.Post != nil {
					return true
				}
				if bodyHasBreakOrReturn(node.Body) {
					return true
				}
				pos := c.FSet.Position(node.Pos())
				findings = append(findings, Finding{
					RuleID: "CA-17", Name: "drivers-outside-use-cases", Path: f.Rel, Line: pos.Line,
					What:   "for {} with no break/return of its own",
					Fix:    "put the loop behind a driver in infrastructure/ that calls the interactor inward",
					Symbol: f.Rel,
				})
			case *ast.CallExpr:
				if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == "time" &&
						(sel.Sel.Name == "Tick" || sel.Sel.Name == "NewTicker") {
						pos := c.FSet.Position(node.Pos())
						findings = append(findings, Finding{
							RuleID: "CA-17", Name: "drivers-outside-use-cases", Path: f.Rel, Line: pos.Line,
							What:   fmt.Sprintf("time.%s(...) call", sel.Sel.Name),
							Fix:    "the ticker belongs to a PeriodicXDriver in infrastructure/, calling the interactor's tick()",
							Symbol: "time." + sel.Sel.Name,
						})
					}
				}
			}
			return true
		})
	}
	return findings
}

func bodyHasBreakOrReturn(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.ReturnStmt:
			found = true
		case *ast.BranchStmt:
			if s.Tok == token.BREAK {
				found = true
			}
		}
		return true
	})
	return found
}

var sqlKeywordRe *regexp.Regexp

// CA-18 queries-outside-code (recommended; N/A unless Config.QueriesDir is set — same convention
// as the Python/TS kits): a string literal that starts with a multi-word SQL phrase, outside the
// generated dir (already excluded at load).
func CheckCA18(c *Ctx) []Finding {
	if c.Config.QueriesDir == "" {
		return nil
	}
	if sqlKeywordRe == nil {
		sqlKeywordRe = regexp.MustCompile("(?i)" + c.Config.SQLKeywordPattern)
	}
	var findings []Finding
	for _, f := range c.Files() {
		ast.Inspect(f.File, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if sqlKeywordRe.MatchString(strings.Trim(lit.Value, "`\"")) {
				pos := c.FSet.Position(lit.Pos())
				findings = append(findings, Finding{
					RuleID: "CA-18", Name: "queries-outside-code", Path: f.Rel, Line: pos.Line,
					What:   "SQL keyword in a string literal",
					Fix:    "move to a named query file, generate typed code (sqlc)",
					Symbol: f.Rel,
				})
			}
			return true
		})
	}
	return findings
}
