package checks

import (
	"fmt"
	"go/ast"
	"go/token"
)

func CheckCA14(c *Ctx) []Finding {
	providerMethods := map[string]bool{}
	for _, f := range c.FilesUnderRel(c.Config.ProvidersDir) {
		for _, decl := range f.File.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || !fn.Name.IsExported() {
				continue
			}
			providerMethods[fn.Name.Name] = true
		}
	}
	portMethods := map[string]bool{}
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
					for _, name := range m.Names {
						portMethods[name.Name] = true
					}
				}
			}
		}
	}
	for _, m := range c.Config.LifecycleMethods {
		delete(providerMethods, m)
	}
	survivors := map[string]bool{}
	for m := range providerMethods {
		if !portMethods[m] {
			survivors[m] = true
		}
	}
	var findings []Finding
	for _, f := range c.FilesInRing("bootstrap") {
		ast.Inspect(f.File, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !survivors[sel.Sel.Name] {
				return true
			}
			pos := c.FSet.Position(call.Pos())
			findings = append(findings, Finding{
				RuleID: "CA-14", Name: "probe-through-ports", Path: f.Rel, Line: pos.Line,
				What:   fmt.Sprintf("bootstrap calls %s(...), a provider method no port declares", sel.Sel.Name),
				Fix:    "ask the question through the port the use cases use, not the provider directly",
				Symbol: sel.Sel.Name,
			})
			return true
		})
	}
	return findings
}

var wiringBannedCalls = map[string]bool{
	"Open": true, "Ping": true, "Connect": true, "Dial": true, "Start": true,
}

// CA-15 composition-root-wires (Go form): the wiring file and every file under FactoriesDir have
// no call to Open/Ping/Connect/Dial/Start (method-name match) or http.Get, and no goroutine (`go`
// stmt). A feature factory is wiring split out of the builder, so it wires and never works too.
func CheckCA15(c *Ctx) []Finding {
	var findings []Finding
	if f, ok := c.byRel[c.Config.WiringModule]; ok { // RP-5 reports a missing wiring module
		findings = append(findings, wiringFileFindings(c, f, "the wiring module", "wire() constructs only")...)
	}
	for _, f := range c.FilesUnderRel(c.Config.FactoriesDir) {
		findings = append(findings, wiringFileFindings(c, f, "a feature factory", "a factory constructs only")...)
	}
	return findings
}

// wiringFileFindings reports CA-15 lifecycle calls and goroutines in one wiring file; where names
// the file's role in the finding text, constructs the fix's opening clause.
func wiringFileFindings(c *Ctx, f *FileInfo, where, constructs string) []Finding {
	var findings []Finding
	ast.Inspect(f.File, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.GoStmt:
			pos := c.FSet.Position(node.Pos())
			findings = append(findings, Finding{
				RuleID: "CA-15", Name: "composition-root-wires", Path: f.Rel, Line: pos.Line,
				What:   "goroutine in " + where,
				Fix:    constructs + "; move concurrency to Container.Start()",
				Symbol: "go-stmt",
			})
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
				if x, ok := sel.X.(*ast.Ident); ok && x.Name == "http" && sel.Sel.Name == "Get" {
					pos := c.FSet.Position(node.Pos())
					findings = append(findings, Finding{
						RuleID: "CA-15", Name: "composition-root-wires", Path: f.Rel, Line: pos.Line,
						What:   "http.Get(...) call in " + where,
						Fix:    constructs + " and opens nothing; move the network call to Container.Start()",
						Symbol: "http.Get",
					})
					return true
				}
				if wiringBannedCalls[sel.Sel.Name] {
					pos := c.FSet.Position(node.Pos())
					findings = append(findings, Finding{
						RuleID: "CA-15", Name: "composition-root-wires", Path: f.Rel, Line: pos.Line,
						What:   fmt.Sprintf("%s(...) call in %s", sel.Sel.Name, where),
						Fix:    constructs + " and opens nothing; move the lifecycle call to Container.Start()",
						Symbol: sel.Sel.Name,
					})
				}
			}
		}
		return true
	})
	return findings
}

// CA-17 triggers-outside-use-cases (Go form): an infinite `for {}` loop whose body waits on the
// clock or the world (break-on-stop-flag included), or a `time.Tick`/`time.NewTicker` call, under
// usecases/. Triggers are driving adapters in interfaces/<trigger>/ (e.g. interfaces/scheduling/).
