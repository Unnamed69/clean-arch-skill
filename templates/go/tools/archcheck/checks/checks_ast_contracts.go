package checks

import (
	"fmt"
	"go/ast"
	"go/token"
)

func CheckCA11(c *Ctx) []Finding {
	var findings []Finding
	for _, f := range c.FilesUnderRel(c.Config.PortsDir) {
		for _, decl := range f.File.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				iface, ok := ts.Type.(*ast.InterfaceType)
				if !ok || iface.Methods == nil {
					continue
				}
				for _, m := range iface.Methods.List {
					ft, ok := m.Type.(*ast.FuncType)
					if !ok || ft.Results == nil {
						continue
					}
					nonError := 0
					for _, r := range ft.Results.List {
						n := 1
						if len(r.Names) > 0 {
							n = len(r.Names)
						}
						if !isErrorType(r.Type) {
							nonError += n
						}
					}
					if nonError > 1 {
						methodName := "?"
						if len(m.Names) > 0 {
							methodName = m.Names[0].Name
						}
						pos := c.FSet.Position(m.Pos())
						findings = append(findings, Finding{
							RuleID: "CA-11", Name: "named-port-shapes", Path: f.Rel, Line: pos.Line,
							What:   fmt.Sprintf("%s.%s returns %d non-error results", ts.Name.Name, methodName, nonError),
							Fix:    "return a named record instead of multiple bare results",
							Symbol: ts.Name.Name + "." + methodName,
						})
					}
				}
			}
		}
	}
	return findings
}

func isErrorType(t ast.Expr) bool {
	ident, ok := t.(*ast.Ident)
	return ok && ident.Name == "error"
}

// CA-12 read-ports-directly (Go form): a type assertion to an ANONYMOUS interface with a
// fallback (`if v, ok := x.(interface{ Foo() T }); ok { ... } else { ... }`) in domain/, usecases/
// or bootstrap/ — hedging on a contract this ring owns instead of declaring the member on the
// port and reading it directly.
func CheckCA12(c *Ctx) []Finding {
	scoped := map[string]bool{}
	for _, r := range c.Config.ContractOwningRings {
		scoped[r] = true
	}
	var files []*FileInfo
	for _, f := range c.Files() {
		if scoped[f.Ring] {
			files = append(files, f)
		}
	}
	return scanAnonInterfaceFallback(c, files)
}

// scanAnonInterfaceFallback is CA-12's core AST shape, factored out so the unlayered smell scan
// (smellscan.go) can run it UNSCOPED (no ring restriction — there are no rings yet).
func scanAnonInterfaceFallback(c *Ctx, files []*FileInfo) []Finding {
	var findings []Finding
	for _, f := range files {
		ast.Inspect(f.File, func(n ast.Node) bool {
			ifStmt, ok := n.(*ast.IfStmt)
			if !ok || ifStmt.Else == nil || ifStmt.Init == nil {
				return true
			}
			assign, ok := ifStmt.Init.(*ast.AssignStmt)
			if !ok || len(assign.Rhs) != 1 {
				return true
			}
			ta, ok := assign.Rhs[0].(*ast.TypeAssertExpr)
			if !ok || ta.Type == nil {
				return true
			}
			if _, ok := ta.Type.(*ast.InterfaceType); !ok {
				return true
			}
			pos := c.FSet.Position(ifStmt.Pos())
			findings = append(findings, Finding{
				RuleID: "CA-12", Name: "read-ports-directly", Path: f.Rel, Line: pos.Line,
				What:   f.LineText(pos.Line),
				Fix:    "declare the member on the port and read it directly",
				Symbol: f.Rel,
			})
			return true
		})
	}
	return findings
}

// CA-13 null-object-not-null (Go form, limited): a nil comparison on a field access through the
// method RECEIVER — `if r.collaborator != nil` / `== nil` — inside domain/, usecases/,
// interfaces/ or bootstrap/. This catches the common shape (a nilable collaborator field guarded
// at every call site) but not a nilable CONSTRUCTOR PARAMETER compared before being assigned to a
// field (no type info is available without go/types + full module resolution, which this
// stdlib-only tool does not attempt — see lang/go.md's "not mechanically checkable" list).
func CheckCA13(c *Ctx) []Finding {
	scoped := map[string]bool{}
	for _, r := range c.Config.NullableCollaboratorRings {
		scoped[r] = true
	}
	var findings []Finding
	for _, f := range c.Files() {
		if !scoped[f.Ring] {
			continue
		}
		for _, decl := range f.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil || len(fn.Recv.List) == 0 {
				continue
			}
			recvName := ""
			if len(fn.Recv.List[0].Names) > 0 {
				recvName = fn.Recv.List[0].Names[0].Name
			}
			if recvName == "" || recvName == "_" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				be, ok := n.(*ast.BinaryExpr)
				if !ok || (be.Op != token.EQL && be.Op != token.NEQ) {
					return true
				}
				sel, other := selAndNil(be.X, be.Y)
				if sel == nil {
					return true
				}
				_ = other
				x, ok := sel.X.(*ast.Ident)
				if !ok || x.Name != recvName {
					return true
				}
				pos := c.FSet.Position(be.Pos())
				findings = append(findings, Finding{
					RuleID: "CA-13", Name: "null-object-not-null", Path: f.Rel, Line: pos.Line,
					What:   fmt.Sprintf("%s.%s nil-checked on the receiver — a nullable collaborator field", recvName, sel.Sel.Name),
					Fix:    "make it a required constructor param; ship a Null Object implementing the port for the off case",
					Symbol: recvName + "." + sel.Sel.Name,
				})
				return true
			})
		}
	}
	return findings
}

func selAndNil(a, b ast.Expr) (*ast.SelectorExpr, ast.Expr) {
	if isNilIdent(b) {
		if sel, ok := a.(*ast.SelectorExpr); ok {
			return sel, b
		}
	}
	if isNilIdent(a) {
		if sel, ok := b.(*ast.SelectorExpr); ok {
			return sel, a
		}
	}
	return nil, nil
}

func isNilIdent(e ast.Expr) bool {
	ident, ok := e.(*ast.Ident)
	return ok && ident.Name == "nil"
}

// CA-14 probe-through-ports: {public provider methods} - {names any port declares} -
// {lifecycle pair}; any call to a survivor in bootstrap/ fails. Name-based, per rules.md — a
// derived guard set, so a rename cannot silently hollow it out (the test asserts the original
// offender is still in the derived survivor set).
