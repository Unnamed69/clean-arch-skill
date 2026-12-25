package checks

import (
	"fmt"
	"go/ast"
)

const (
	ca30Name = "no-flag-arguments"
	ca30Fix  = "pass what the flag was worked out from, a named value, or split the function in two (CA-30)"
)

// CheckCA30 no-flag-arguments: no function, method or interface method of a hand-written file
// takes a `bool`, `*bool` or `...bool` parameter. One finding per boolean parameter, at the
// function's line, naming the function (`Type.Method` for a method) and the parameter. A result,
// a struct field, a func-typed parameter that itself takes a bool and a function literal are not
// flagged. nil when Config.FlagArgumentCheck is off (RunAll reports N/A).
func CheckCA30(c *Ctx) []Finding {
	if !c.Config.FlagArgumentCheck {
		return nil
	}
	var findings []Finding
	for _, f := range c.Files() {
		report := func(name string, signature *ast.FuncType, at ast.Node) {
			for _, parameter := range booleanParameters(signature) {
				findings = append(findings, Finding{
					RuleID: "CA-30", Name: ca30Name, Path: f.Rel, Line: c.FSet.Position(at.Pos()).Line,
					What:   fmt.Sprintf("`%s` takes the boolean parameter `%s`", name, parameter),
					Fix:    ca30Fix,
					Symbol: name,
				})
			}
		}
		ast.Inspect(f.File, func(n ast.Node) bool {
			switch d := n.(type) {
			case *ast.FuncDecl:
				name := d.Name.Name
				if receiver := receiverTypeName(d); receiver != "" {
					name = receiver + "." + name
				}
				report(name, d.Type, d)
			case *ast.TypeSpec:
				iface, ok := d.Type.(*ast.InterfaceType)
				if !ok || iface.Methods == nil {
					return true
				}
				for _, m := range iface.Methods.List {
					signature, ok := m.Type.(*ast.FuncType)
					if !ok || len(m.Names) == 0 {
						continue // an embedded interface or a type union
					}
					report(d.Name.Name+"."+m.Names[0].Name, signature, m)
				}
			}
			return true
		})
	}
	return findings
}

// booleanParameters returns the name of every parameter of signature whose type is `bool`,
// `*bool` or `...bool`, in order. An unnamed or blank (`_`) one is named by its 1-based position
// (`#2`), so two of them stay two findings.
func booleanParameters(signature *ast.FuncType) []string {
	var names []string
	position := 0
	for _, field := range signature.Params.List {
		flagged := isBooleanParameterType(field.Type)
		if len(field.Names) == 0 {
			position++
			if flagged {
				names = append(names, fmt.Sprintf("#%d", position))
			}
			continue
		}
		for _, name := range field.Names {
			position++
			switch {
			case !flagged:
			case name.Name == "_":
				names = append(names, fmt.Sprintf("#%d", position))
			default:
				names = append(names, name.Name)
			}
		}
	}
	return names
}

// isBooleanParameterType reports whether t is `bool`, `*bool` or `...bool`. A func type that takes
// a bool, `[]bool` and a named type are not: the rule is about the flag itself.
func isBooleanParameterType(t ast.Expr) bool {
	switch x := t.(type) {
	case *ast.StarExpr:
		t = x.X
	case *ast.Ellipsis:
		t = x.Elt
	}
	ident, ok := t.(*ast.Ident)
	return ok && ident.Name == "bool"
}

// receiverTypeName returns the receiver's type name of a method (`Gate` for `func (g *Gate[T]) …`),
// or "" for a plain function.
func receiverTypeName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	t := fn.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.ParenExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}
