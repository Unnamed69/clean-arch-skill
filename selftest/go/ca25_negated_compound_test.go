// CA-25 named-predicates-over-negated-compounds: `!(a && b)` / `!(a || b)` fail; the De Morgan
// form and simple mixes pass; the rule is N/A when switched off.
package selftest

import "testing"

func gateFile(expr string) map[string]string {
	return map[string]string{"internal/domain/gate.go": `package domain

type Gate struct {
	a, b, s, x bool
	n, m       int
}

func (g Gate) Open() bool {
	a, b, s, x, n, m := g.a, g.b, g.s, g.x, g.n, g.m
	_, _, _, _, _, _ = a, b, s, x, n, m
	return ` + expr + `
}
`}
}

func TestCA25NegatedCompoundFails(t *testing.T) {
	for _, expr := range []string{"!(a && b)", "!(a || b)", "!((a || b))"} {
		t.Run(expr, func(t *testing.T) {
			root := cleanCopy(t, "")
			plant(t, root, gateFile(expr))
			found := runAll(t, root)
			want := "`!(...)` over an &&/||"
			if len(found) != 1 || found[0].RuleID != "CA-25" || found[0].Line != 11 || found[0].What != want {
				t.Errorf("expected one CA-25 at line 11, got %v", findingTuples(found))
			}
		})
	}
}

func TestCA25NamedOrSimpleShapesPass(t *testing.T) {
	for _, expr := range []string{"!a || !b", "n < m && !s", "!x", "!(n < m)"} {
		t.Run(expr, func(t *testing.T) {
			root := cleanCopy(t, "")
			plant(t, root, gateFile(expr))
			if found := runAll(t, root); len(found) != 0 {
				t.Errorf("expected zero findings, got %v", findingTuples(found))
			}
		})
	}
}

func TestCA25OffIsNA(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, gateFile("!(a && b)"))
	cfg := fixtureConfig()
	cfg.NegatedCompoundCheck = false
	found, na := runAllNA(t, root, cfg)
	if len(found) != 0 {
		t.Errorf("expected zero findings with the check off, got %v", findingTuples(found))
	}
	if !hasRule(na, "CA-25") {
		t.Errorf("expected CA-25 among N/A rules, got %v", na)
	}
}
