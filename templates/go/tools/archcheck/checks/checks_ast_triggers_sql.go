package checks

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"strings"
)

func CheckCA17(c *Ctx) []Finding {
	return scanInfiniteLoopsAndTickers(c, c.FilesInRing("usecases"))
}

// scanInfiniteLoopsAndTickers is CA-17's core AST shape, factored out so the unlayered smell
// scan (smellscan.go) can run it UNSCOPED.
//
// An infinite-form loop (`for {}`) is flagged only when its body WAITS ON THE CLOCK OR THE WORLD
// — a daemon shape, not a synchronous scan/parse loop. `break`/`return` no longer exempts it: a
// daemon that breaks on a stop flag is still a daemon (rules.md CA-17 Tripwire). A synchronous
// `for {}` with no wait (a greedy match/scan loop, break or not) stays legal and is NOT flagged.
func scanInfiniteLoopsAndTickers(c *Ctx, files []*FileInfo) []Finding {
	var findings []Finding
	for _, f := range files {
		ast.Inspect(f.File, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.ForStmt:
				if node.Cond != nil || node.Init != nil || node.Post != nil {
					return true
				}
				if !loopBodyWaits(node.Body) {
					return true
				}
				pos := c.FSet.Position(node.Pos())
				findings = append(findings, Finding{
					RuleID: "CA-17", Name: "triggers-outside-use-cases", Path: f.Rel, Line: pos.Line,
					What:   "for {} that waits on the clock or the world (a daemon loop, break-on-stop-flag included)",
					Fix:    "put the loop behind a *Timer in interfaces/scheduling/ that calls the interactor inward",
					Symbol: f.Rel,
				})
			case *ast.CallExpr:
				if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == "time" &&
						(sel.Sel.Name == "Tick" || sel.Sel.Name == "NewTicker") {
						pos := c.FSet.Position(node.Pos())
						findings = append(findings, Finding{
							RuleID: "CA-17", Name: "triggers-outside-use-cases", Path: f.Rel, Line: pos.Line,
							What:   fmt.Sprintf("time.%s(...) call", sel.Sel.Name),
							Fix:    "the ticker belongs to a PeriodicXTimer in interfaces/scheduling/, calling the interactor's Tick()",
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

// loopBodyWaits reports whether body WAITS ON THE CLOCK OR THE WORLD: time.Sleep/time.After/
// time.Tick, a receive from a `.C` ticker/timer channel, `<-ctx.Done()`, or any select statement.
// It scans the body's own statements only — it does NOT descend into a nested function literal
// (closure) body, so a daemon that merely constructs a callback which itself waits is not
// miscredited to the outer loop.
func loopBodyWaits(body *ast.BlockStmt) bool {
	waits := false
	ast.Inspect(body, func(n ast.Node) bool {
		if waits {
			return false
		}
		switch node := n.(type) {
		case *ast.FuncLit:
			return false // don't descend into a nested closure's own body
		case *ast.SelectStmt:
			waits = true
			return false
		case *ast.UnaryExpr:
			if node.Op == token.ARROW { // any channel receive blocks: a ticker's .C, ctx.Done(), a work queue
				waits = true
				return false
			}
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "time" &&
					(sel.Sel.Name == "Sleep" || sel.Sel.Name == "After" || sel.Sel.Name == "Tick") {
					waits = true
					return false
				}
			}
		}
		return true
	})
	return waits
}

var sqlKeywordRe *regexp.Regexp

// CA-18 queries-outside-code (recommended; N/A unless Config.QueriesDir is set — same convention
// as the Python/TS kits): a string literal that starts with a multi-word SQL phrase, outside the
// generated dir (already excluded at load), in a package that can run SQL (filesThatCanRunSQL).
// A package that cannot reach the database may hold a literal that only looks like SQL, such as
// an outside system's event type "update:status".
func CheckCA18(c *Ctx) []Finding {
	if c.Config.QueriesDir == "" {
		return nil
	}
	if sqlKeywordRe == nil {
		sqlKeywordRe = regexp.MustCompile("(?i)" + c.Config.SQLKeywordPattern)
	}
	var findings []Finding
	for _, f := range filesThatCanRunSQL(c) {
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

// filesThatCanRunSQL is the hand-written files CA-18 judges: every file of a package (a
// directory) in which some file imports a database driver (Config.SQLDriverImports) or a package
// under a generated dir (generated queries hand out an executor that takes SQL text). The whole
// package counts because a file calls the methods of a handle its package holds without
// importing the handle's package. Any import form counts, blank and dot included. A statement
// kept in a package that imports neither and handed to another package's method that takes SQL
// text is not seen.
func filesThatCanRunSQL(c *Ctx) []*FileInfo {
	roots := append([]string{}, c.Config.SQLDriverImports...)
	for _, g := range c.Config.GeneratedDirs {
		roots = append(roots, c.ModulePath+"/"+c.Config.SrcRoot+"/"+g)
	}
	reaches := map[string]bool{}
	for _, f := range c.Files() {
		if importsUnderAny(f, roots) {
			reaches[path.Dir(f.Rel)] = true
		}
	}
	var files []*FileInfo
	for _, f := range c.Files() {
		if reaches[path.Dir(f.Rel)] {
			files = append(files, f)
		}
	}
	return files
}

// importsUnderAny reports whether f imports a path equal to one of roots or under it on a
// path-segment boundary ("github.com/jackc/pgx" covers ".../pgx/v5/pgxpool", not ".../pgxyz").
func importsUnderAny(f *FileInfo, roots []string) bool {
	for _, imp := range f.Imports {
		for _, r := range roots {
			if imp.Path == r || strings.HasPrefix(imp.Path, r+"/") {
				return true
			}
		}
	}
	return false
}
