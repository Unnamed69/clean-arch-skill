package checks

import (
	"go/ast"
	"go/token"
)

const ca25Name = "named-predicates-over-negated-compounds"

// CheckCA25 named-predicates-over-negated-compounds: no `!(a && b)` / `!(a || b)` in any
// hand-written file — the negated compound gets a name (`for !b.drained()`). The De Morgan form
// (`!a || !b`) and simple mixes (`n < m && !s`) are not flagged. nil when
// Config.NegatedCompoundCheck is off (RunAll reports N/A).
func CheckCA25(c *Ctx) []Finding {
	if !c.Config.NegatedCompoundCheck {
		return nil
	}
	var findings []Finding
	for _, f := range c.Files() {
		ast.Inspect(f.File, func(n ast.Node) bool {
			if isNegatedCompound(n) {
				findings = append(findings, Finding{
					RuleID: "CA-25", Name: ca25Name, Path: f.Rel, Line: c.FSet.Position(n.Pos()).Line,
					What:   "`!(...)` over an &&/||",
					Fix:    "extract a named predicate (`for !b.drained()`); never De Morgan it into `!a || !b`",
					Symbol: f.Rel,
				})
			}
			return true
		})
	}
	return findings
}

// isNegatedCompound reports whether n is `!` applied to a (parenthesised) && or || expression.
func isNegatedCompound(n ast.Node) bool {
	u, ok := n.(*ast.UnaryExpr)
	if !ok || u.Op != token.NOT {
		return false
	}
	x := u.X
	for {
		p, ok := x.(*ast.ParenExpr)
		if !ok {
			break
		}
		x = p.X
	}
	b, ok := x.(*ast.BinaryExpr)
	return ok && (b.Op == token.LAND || b.Op == token.LOR)
}
