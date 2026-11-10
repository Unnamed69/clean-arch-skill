package checks

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
)

// constructorNameRe matches a constructor name: a bare New (Go convention: pkg.New when the
// package has one primary type, as in log.New) or NewX. Newfoo, Newer, new and New_ do not match.
var constructorNameRe = regexp.MustCompile(`^New([A-Z]\w*)?$`)

// CA-05 constructor-injection (heuristic, mirrors the Python/TS kits' soft heuristic — "constructs
// no collaborator" stays review in every kit): inside a constructor (New or NewX) outside utils/,
// a call to ANOTHER local constructor-shaped func (New or NewX) means the constructor is building
// its own collaborator instead of taking it as a parameter.
func CheckCA05(c *Ctx) []Finding {
	var findings []Finding
	for _, f := range c.Files() {
		if f.Ring == "utils" || f.Ring == "__entrypoint__" {
			continue
		}
		for _, decl := range f.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil {
				continue
			}
			if !constructorNameRe.MatchString(fn.Name.Name) {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				ident, ok := unwrapGenericCallee(call.Fun).(*ast.Ident)
				if !ok || !constructorNameRe.MatchString(ident.Name) || ident.Name == fn.Name.Name {
					return true
				}
				pos := c.FSet.Position(call.Pos())
				findings = append(findings, Finding{
					RuleID: "CA-05", Name: "constructor-injection", Path: f.Rel, Line: pos.Line,
					What:   fmt.Sprintf("%s constructs its own collaborator via %s(...) instead of taking it as a parameter", fn.Name.Name, ident.Name),
					Fix:    "take it as a constructor parameter; build it at the composition root",
					Symbol: fn.Name.Name,
				})
				return true
			})
		}
	}
	return findings
}

// unwrapGenericCallee strips explicit type arguments (`NewBuffer[T]`, `NewPair[K, V]`) so a
// generic constructor call is judged by its base name like a non-generic one.
func unwrapGenericCallee(e ast.Expr) ast.Expr {
	switch fn := e.(type) {
	case *ast.IndexExpr:
		return fn.X
	case *ast.IndexListExpr:
		return fn.X
	}
	return e
}

var sentinelErrorCallRe = regexp.MustCompile(`^(errors\.New|fmt\.Errorf)$`)

func calleeName(e ast.Expr) string {
	switch fn := e.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		if x, ok := fn.X.(*ast.Ident); ok {
			return x.Name + "." + fn.Sel.Name
		}
	}
	return ""
}

// CA-06 no-free-functions (Go form): a package-level func outside utils/ that is not a
// constructor (New or NewX) or main (in cmd/) is a FAIL. init() is FAIL outside cmd/ (a boot-order
// surprise CA-10 also cares about). A package-level var holding a non-constant is a FAIL —
// sentinel `errors.New`/`fmt.Errorf` vars are the allowed exception.
func CheckCA06(c *Ctx) []Finding {
	var findings []Finding
	for _, f := range c.Files() {
		if f.Ring == "utils" {
			continue
		}
		for _, decl := range f.File.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil {
					continue // method, not a free function
				}
				pos := c.FSet.Position(d.Pos())
				switch {
				case d.Name.Name == "init":
					if f.Ring != "__entrypoint__" {
						findings = append(findings, Finding{
							RuleID: "CA-06", Name: "no-free-functions", Path: f.Rel, Line: pos.Line,
							What:   "init() outside cmd/",
							Fix:    "do the work explicitly in main() or the composition root; delete init()",
							Symbol: "init",
						})
					}
				case d.Name.Name == "main" && f.Ring == "__entrypoint__":
					// the entry point — allowed.
				case constructorNameRe.MatchString(d.Name.Name):
					// a constructor — allowed.
				default:
					findings = append(findings, Finding{
						RuleID: "CA-06", Name: "no-free-functions", Path: f.Rel, Line: pos.Line,
						What:   fmt.Sprintf("package-level func %s outside utils/", d.Name.Name),
						Fix:    "fold into a struct as a method; generic pure logic moves to internal/utils",
						Symbol: d.Name.Name,
					})
				}
			case *ast.GenDecl:
				if d.Tok != token.VAR {
					continue
				}
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					if isSentinelErrorVar(vs) {
						continue
					}
					pos := c.FSet.Position(vs.Pos())
					for _, name := range vs.Names {
						if name.Name == "_" {
							continue
						}
						findings = append(findings, Finding{
							RuleID: "CA-06", Name: "no-free-functions", Path: f.Rel, Line: pos.Line,
							What:   fmt.Sprintf("package-level var %s holds mutable/non-constant state", name.Name),
							Fix:    "move the state into a struct field, built through a constructor",
							Symbol: name.Name,
						})
					}
				}
			}
		}
	}
	return findings
}

func isSentinelErrorVar(vs *ast.ValueSpec) bool {
	if len(vs.Values) != 1 {
		return false
	}
	call, ok := vs.Values[0].(*ast.CallExpr)
	if !ok {
		return false
	}
	return sentinelErrorCallRe.MatchString(calleeName(call.Fun))
}

// CA-09 no-service-locator (Go form): package-level registries / context.WithValue used to carry
// collaborators. Grep-shaped, over raw source lines, same mechanism as the Python/TS kits (and
// subject to the same double-pattern-match-on-one-line dedupe — see DedupeFindings).
// contextWithValueRe identifies the ONE pattern in Config.ServiceLocatorPatterns that also fires
// on entirely legitimate code: passing a request-scoped VALUE (a user id, a trace id) through
// context.Context is a normal Go idiom, indistinguishable by regex from stashing a COLLABORATOR
// in context (the actual CA-09 smell) without type information this stdlib-only tool does not
// have. Real-code scan finding (dashboard-service's internal/app/domain/contextkey/contextkey.go
// — WithUserID/WithUserPayload) confirmed this false-positive shape, so a context.WithValue match
// is downgraded to REVIEW; ServiceLocator/sync.OnceValue matches (which have no legitimate
// non-DI use) stay FAIL.
var contextWithValueRe = regexp.MustCompile(`\bcontext\.WithValue\(`)
