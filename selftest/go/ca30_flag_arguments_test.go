// CA-30 no-flag-arguments: a `bool`, `*bool` or `...bool` parameter of a function, a method or an
// interface method fails, one finding per parameter at the function's line; a bool result, a
// struct field, a func-typed parameter and a function literal pass; the rule is N/A when
// switched off.
package selftest

import (
	"reflect"
	"testing"

	"example.com/app/tools/archcheck/checks"
)

const ca30Fix = "pass what the flag was worked out from, a named value, or split the function in two (CA-30)"

// ca30Finding is the part of a CA-30 finding the tests compare.
type ca30Finding struct {
	Line int
	What string
}

func ca30What(function, parameter string) string {
	return "`" + function + "` takes the boolean parameter `" + parameter + "`"
}

// flagGate is a domain file whose declarations start at line 5.
func flagGate(declarations string) map[string]string {
	return map[string]string{"internal/domain/gate.go": `package domain

type Gate struct{ open bool }

` + declarations + "\n"}
}

// flagHelper is a utils file (the one ring where a package-level func is legal, CA-06) whose
// declarations start at line 3.
func flagHelper(declarations string) map[string]string {
	return map[string]string{"internal/utils/flags.go": "package utils\n\n" + declarations + "\n"}
}

func TestCA30BooleanParameterFails(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		path  string
		want  []ca30Finding
	}{
		{
			name:  "function",
			files: flagHelper("func Decide(applierError error, runWasCancelled bool) error { return applierError }"),
			path:  "internal/utils/flags.go",
			want:  []ca30Finding{{3, ca30What("Decide", "runWasCancelled")}},
		},
		{
			name:  "method",
			files: flagGate("// Set opens or closes the gate.\nfunc (g *Gate) Set(open bool) { g.open = open }"),
			path:  "internal/domain/gate.go",
			want:  []ca30Finding{{6, ca30What("Gate.Set", "open")}},
		},
		{
			name:  "interface method",
			files: flagGate("type Switch interface {\n\tName() string\n\tTurn(on bool) error\n}"),
			path:  "internal/domain/gate.go",
			want:  []ca30Finding{{7, ca30What("Switch.Turn", "on")}},
		},
		{
			name:  "interface method with an unnamed parameter",
			files: flagGate("type Switch interface {\n\tTurn(string, bool) error\n}"),
			path:  "internal/domain/gate.go",
			want:  []ca30Finding{{6, ca30What("Switch.Turn", "#2")}},
		},
		{
			name:  "pointer to bool",
			files: flagGate("func (g Gate) Filter(onlyOpen *bool) bool { return onlyOpen == nil || *onlyOpen == g.open }"),
			path:  "internal/domain/gate.go",
			want:  []ca30Finding{{5, ca30What("Gate.Filter", "onlyOpen")}},
		},
		{
			name:  "variadic bool",
			files: flagGate("func (g Gate) All(others ...bool) bool { return g.open && len(others) == 0 }"),
			path:  "internal/domain/gate.go",
			want:  []ca30Finding{{5, ca30What("Gate.All", "others")}},
		},
		{
			name:  "two bools in one grouped parameter",
			files: flagGate("func (g Gate) Both(name string, a, b bool) bool {\n\treturn name != \"\" && a == b && g.open\n}"),
			path:  "internal/domain/gate.go",
			want:  []ca30Finding{{5, ca30What("Gate.Both", "a")}, {5, ca30What("Gate.Both", "b")}},
		},
		{
			name:  "two blank bools stay two findings",
			files: flagGate("func (g Gate) Ignore(_, _ bool) bool { return g.open }"),
			path:  "internal/domain/gate.go",
			want:  []ca30Finding{{5, ca30What("Gate.Ignore", "#1")}, {5, ca30What("Gate.Ignore", "#2")}},
		},
		{
			name:  "method on a generic receiver",
			files: flagGate("type Box[T any] struct{ value T }\n\nfunc (b *Box[T]) Keep(value T, replace bool) {\n\tif replace {\n\t\tb.value = value\n\t}\n}"),
			path:  "internal/domain/gate.go",
			want:  []ca30Finding{{7, ca30What("Box.Keep", "replace")}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := cleanCopy(t, "")
			plant(t, root, tc.files)
			found := runAll(t, root)
			var got []ca30Finding
			for _, f := range found {
				if f.RuleID != "CA-30" || f.Path != tc.path || f.Fix != ca30Fix || f.Name != "no-flag-arguments" {
					t.Errorf("unexpected finding %s %s:%d — %s (fix: %s)", f.RuleID, f.Path, f.Line, f.What, f.Fix)
				}
				got = append(got, ca30Finding{f.Line, f.What})
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("expected %v, got %v", tc.want, got)
			}
		})
	}
}

func TestCA30ShapesThatAreNotFlagArgumentsPass(t *testing.T) {
	cases := map[string]string{
		"bool result":                            "func (g Gate) Open() bool { return g.open }",
		"named bool result":                      "func (g Gate) State() (open bool, err error) { return g.open, nil }",
		"struct field":                           "type Lamp struct {\n\tOn  bool\n\tDim *bool\n}",
		"func-typed parameter that takes a bool": "func (g Gate) Each(visit func(open bool) error) error { return visit(g.open) }",
		"function literal":                       "func (g Gate) Toggle() bool {\n\tflip := func(open bool) bool { return !open }\n\treturn flip(g.open)\n}",
		"interface method with a bool result and a func-typed parameter": "type Probe interface {\n\tReady() bool\n\tWatch(notify func(ready bool))\n}",
	}
	for name, declarations := range cases {
		t.Run(name, func(t *testing.T) {
			root := cleanCopy(t, "")
			plant(t, root, flagGate(declarations))
			if found := runAll(t, root); len(found) != 0 {
				t.Errorf("expected zero findings, got %v", findingTuples(found))
			}
		})
	}
}

func TestCA30OnByDefaultAndRankedS4(t *testing.T) {
	if !checks.DefaultConfig().FlagArgumentCheck {
		t.Error("expected FlagArgumentCheck on by default")
	}
	if got := checks.Severity["CA-30"]; got != "S4" {
		t.Errorf("expected CA-30 ranked S4, got %q", got)
	}
}

func TestCA30OffIsNA(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, flagGate("func (g *Gate) Set(open bool) { g.open = open }"))
	cfg := fixtureConfig()
	cfg.FlagArgumentCheck = false
	found, na := runAllNA(t, root, cfg)
	if len(found) != 0 {
		t.Errorf("expected zero findings with the check off, got %v", findingTuples(found))
	}
	if !hasRule(na, "CA-30") {
		t.Errorf("expected CA-30 among N/A rules, got %v", na)
	}
	if _, na := runAllNA(t, root, fixtureConfig()); hasRule(na, "CA-30") {
		t.Errorf("expected CA-30 to run by default, got N/A rules %v", na)
	}
}

func TestCA30SwitchReadsFromTheProjectConfigFile(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, flagGate("func (g *Gate) Set(open bool) { g.open = open }"))
	plant(t, root, map[string]string{checks.ProjectConfigFile: `{"flag_argument_check": false}`})
	cfg, err := checks.ProjectConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FlagArgumentCheck {
		t.Fatal("expected flag_argument_check: false to switch the check off")
	}
	found, na := runAllNA(t, root, cfg)
	if len(found) != 0 || !hasRule(na, "CA-30") {
		t.Errorf("expected zero findings and CA-30 N/A, got %v and %v", findingTuples(found), na)
	}
}

// A method that must keep its boolean parameter (an outside interface declares it) is listed in
// the exceptions with its reason and owner; the entry silences that method only.
func TestCA30ExceptionSilencesOneFunction(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, flagGate("func (g *Gate) Set(open bool) { g.open = open }\n\nfunc (g *Gate) Lock(force bool) { g.open = !force }"))
	cfg := fixtureConfig()
	cfg.ArchExceptions = []checks.ArchException{{
		Rule: "CA-30", Path: "internal/domain/gate.go:Gate.Set",
		Reason: "an outside interface declares Set(bool)", Owner: "selftest",
	}}
	found := runAllWith(t, root, cfg)
	want := ca30What("Gate.Lock", "force")
	if len(found) != 1 || found[0].RuleID != "CA-30" || found[0].Line != 7 || found[0].What != want {
		t.Errorf("expected one CA-30 at line 7 with %q, got %v", want, findingTuples(found))
	}
}
