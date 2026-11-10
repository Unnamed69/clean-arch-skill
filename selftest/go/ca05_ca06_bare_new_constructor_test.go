// A Go constructor is a bare New (pkg.New, one primary type per package) or NewX: the same name
// set for CA-05, CA-06 and the smell scan.
package selftest

import "testing"

func TestCA06BareNewIsAConstructor(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{"internal/domain/loader.go": `package domain

type Loader struct{}

func New() *Loader { return &Loader{} }
`})
	if found := runAll(t, root); len(found) != 0 {
		t.Errorf("expected no findings, got %v", findingTuples(found))
	}
}

func TestCA06NewLookalikesAreFreeFunctions(t *testing.T) {
	for _, name := range []string{"Newfoo", "Newer", "new", "New_"} {
		t.Run(name, func(t *testing.T) {
			root := cleanCopy(t, "")
			plant(t, root, map[string]string{"internal/domain/loader.go": "package domain\n\nfunc " + name + "() int { return 1 }\n"})
			found := runAll(t, root)
			want := "package-level func " + name + " outside utils/"
			if len(found) != 1 || found[0].RuleID != "CA-06" || found[0].What != want {
				t.Errorf("expected one CA-06 %q, got %v", want, findingTuples(found))
			}
		})
	}
}

func TestCA05BareNewBuildingItsCollaboratorIsFlagged(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{"internal/domain/loader.go": `package domain

type Dep struct{}

type Loader struct{ dep *Dep }

func NewDep() *Dep { return &Dep{} }

func New() *Loader { return &Loader{dep: NewDep()} }
`})
	found := runAll(t, root)
	want := "New constructs its own collaborator via NewDep(...) instead of taking it as a parameter"
	if len(found) != 1 || found[0].RuleID != "CA-05" || found[0].What != want {
		t.Errorf("expected one CA-05 %q, got %v", want, findingTuples(found))
	}
}

func TestCA05NewXCallingABareNewIsFlagged(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{"internal/domain/loader.go": `package domain

type Dep struct{}

type Loader struct{ dep *Dep }

func New() *Dep { return &Dep{} }

func NewLoader() *Loader { return &Loader{dep: New()} }
`})
	found := runAll(t, root)
	want := "NewLoader constructs its own collaborator via New(...) instead of taking it as a parameter"
	if len(found) != 1 || found[0].RuleID != "CA-05" || found[0].What != want {
		t.Errorf("expected one CA-05 %q, got %v", want, findingTuples(found))
	}
}
