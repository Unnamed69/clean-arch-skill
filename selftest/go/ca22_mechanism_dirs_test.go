// CA-22 mechanism dirs: the MechanismDirs widening and the tripwire it carries (rules.md CA-22).
package selftest

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/app/tools/archcheck/checks"
)

const mechanismDir = "infrastructure/writebehind"

// mechanismBuffer is a store-agnostic buffer: stdlib + utils only. extraImport, when set, is the
// import on line 5 (the offending edge the tripwire must name).
func mechanismBuffer(extraImport string) string {
	return `package writebehind

import (
	"fixture/internal/utils"
	` + extraImport + `
	"sync"
)

type BatchSink[T any] interface {
	WriteBatch(items []T) error
}

type WriteBehindBuffer[T any] struct {
	mu   sync.Mutex
	sink BatchSink[T]
	cap  int
}

func NewWriteBehindBuffer[T any](sink BatchSink[T], capacity int) *WriteBehindBuffer[T] {
	return &WriteBehindBuffer[T]{sink: sink, cap: utils.OkHelper(capacity)}
}
`
}

// cleanCopy copies fixtures/clean_ok into a temp dir; plant, when non-empty, is written to
// internal/infrastructure/writebehind/buffer.go.
func cleanCopy(t *testing.T, plant string) string {
	t.Helper()
	src := filepath.Join(fixturesDir, "clean_ok")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, r), 0o755)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, r), data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	if plant != "" {
		file := filepath.Join(dst, "internal", filepath.FromSlash(mechanismDir), "buffer.go")
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(plant), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dst
}

func mechanismConfig() checks.Config {
	cfg := fixtureConfig()
	cfg.MechanismDirs = []string{mechanismDir}
	return cfg
}

func findingTuples(found []checks.Finding) [][3]string {
	out := make([][3]string, 0, len(found))
	for _, f := range found {
		out = append(out, [3]string{f.RuleID, f.Path, f.What})
	}
	return out
}

func TestCA22DeclaredMechanismDirWithStdlibOnlyFilePasses(t *testing.T) {
	found := runAllWith(t, cleanCopy(t, mechanismBuffer("")), mechanismConfig())
	if len(found) != 0 {
		t.Errorf("expected no findings, got %v", findingTuples(found))
	}
}

func TestCA22UndeclaredMechanismFileIsALooseModule(t *testing.T) {
	found := runAll(t, cleanCopy(t, mechanismBuffer("")))
	if len(found) != 1 || found[0].RuleID != "CA-22" || found[0].Path != "internal/"+mechanismDir+"/buffer.go" {
		t.Errorf("expected one CA-22 on the buffer, got %v", findingTuples(found))
	}
}

func TestCA22MechanismImportingProjectPackageOutsideUtilsFails(t *testing.T) {
	for _, pkg := range []string{"fixture/internal/domain", "fixture/internal/infrastructure/repositories"} {
		t.Run(pkg, func(t *testing.T) {
			found := runAllWith(t, cleanCopy(t, mechanismBuffer(`_ "`+pkg+`"`)), mechanismConfig())
			want := "mechanism dir `" + mechanismDir + "` imports `" + pkg + "`; a mechanism knows no store, entity or port"
			if len(found) != 1 || found[0].RuleID != "CA-22" || found[0].Line != 5 || found[0].What != want {
				t.Errorf("expected one CA-22 at line 5 with %q, got %v", want, findingTuples(found))
			}
		})
	}
}

func TestCA22DeclaredMechanismDirMissingFailsLoudly(t *testing.T) {
	found := runAllWith(t, cleanCopy(t, ""), mechanismConfig())
	want := "mechanism dir `" + mechanismDir + "` matches no source file"
	if len(found) != 1 || found[0].RuleID != "CA-22" || found[0].What != want {
		t.Errorf("expected one CA-22 %q, got %v", want, findingTuples(found))
	}
}
