// CA-22 mechanism dirs, second half: stdlib-only imports, entry validation, and "only
// repositories compose a mechanism" (rules.md CA-22).
package selftest

import (
	"os"
	"path/filepath"
	"testing"
)

// plant writes files (rel path under root → source) into a fixture copy.
func plant(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, src := range files {
		file := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCA22MechanismImportingThirdPartyFails(t *testing.T) {
	pkg := "github.com/jackc/pgx/v5"
	found := runAllWith(t, cleanCopy(t, mechanismBuffer(`_ "`+pkg+`"`)), mechanismConfig())
	want := "mechanism dir `" + mechanismDir + "` imports third-party `" + pkg + "`; a mechanism is stdlib-only"
	if len(found) != 1 || found[0].RuleID != "CA-22" || found[0].Line != 5 || found[0].What != want {
		t.Errorf("expected one CA-22 at line 5 with %q, got %v", want, findingTuples(found))
	}
}

func TestCA22MechanismImportingEverywhereAllowedModulePasses(t *testing.T) {
	cfg := mechanismConfig()
	if len(cfg.ThirdPartyAllowEverywhere) == 0 || cfg.ThirdPartyAllowEverywhere[0].Module != "github.com/google/uuid" {
		t.Fatalf("kit default everywhere list changed: %v", cfg.ThirdPartyAllowEverywhere)
	}
	found := runAllWith(t, cleanCopy(t, mechanismBuffer(`_ "github.com/google/uuid"`)), cfg)
	if len(found) != 0 {
		t.Errorf("expected no findings, got %v", findingTuples(found))
	}
}

func TestCA22InvalidMechanismDirEntriesFail(t *testing.T) {
	msg := func(dir string) string {
		return "mechanism dir `" + dir + "` must be a sub-dir of infrastructure/ disjoint from providers/, repositories/ and generated dirs"
	}
	loose := [3]string{"CA-22", "internal/" + mechanismDir + "/buffer.go",
		"hand-written file under infrastructure/ outside providers/, repositories/, generated dirs, declared mechanism dirs and the settings module"}
	cases := map[string]struct {
		entries []string
		want    [][3]string
	}{
		// The probe: the infrastructure root itself must not switch the loose-file check off.
		"infra root": {[]string{"infrastructure"}, [][3]string{{"CA-22", "internal/infrastructure", msg("infrastructure")}, loose}},
		"utils":      {[]string{"utils"}, [][3]string{{"CA-22", "internal/utils", msg("utils")}, loose}},
		"providers subdir": {[]string{"infrastructure/providers/x"},
			[][3]string{{"CA-22", "internal/infrastructure/providers/x", msg("infrastructure/providers/x")}, loose}},
		"contains repositories": {[]string{"infrastructure/repositories/.."},
			[][3]string{{"CA-22", "internal/infrastructure/repositories/..", msg("infrastructure/repositories/..")}, loose}},
		"duplicate": {[]string{mechanismDir, mechanismDir + "/"},
			[][3]string{{"CA-22", "internal/" + mechanismDir, msg(mechanismDir)}}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := fixtureConfig()
			cfg.MechanismDirs = tc.entries
			got := findingTuples(runAllWith(t, cleanCopy(t, mechanismBuffer("")), cfg))
			if len(got) != len(tc.want) {
				t.Fatalf("expected %v, got %v", tc.want, got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("finding %d: expected %v, got %v", i, tc.want[i], got[i])
				}
			}
		})
	}
}

func TestCA22GeneratedDirOverlapFails(t *testing.T) {
	cfg := mechanismConfig()
	cfg.GeneratedDirs = []string{mechanismDir + "/gen"}
	found := runAllWith(t, cleanCopy(t, mechanismBuffer("")), cfg)
	want := "mechanism dir `" + mechanismDir + "` must be a sub-dir of infrastructure/ disjoint from providers/, repositories/ and generated dirs"
	if len(found) == 0 || found[0].RuleID != "CA-22" || found[0].Line != 0 || found[0].What != want {
		t.Errorf("expected a line-0 CA-22 %q first, got %v", want, findingTuples(found))
	}
}

func TestCA22ProviderImportingMechanismFails(t *testing.T) {
	root := cleanCopy(t, mechanismBuffer(""))
	plant(t, root, map[string]string{
		"internal/infrastructure/providers/buffered.go": "package providers\n\nimport _ \"fixture/internal/infrastructure/writebehind\"\n",
	})
	found := runAllWith(t, root, mechanismConfig())
	want := "provider imports mechanism `" + mechanismDir + "`; only repositories compose a mechanism"
	if len(found) != 1 || found[0].RuleID != "CA-22" || found[0].Line != 3 || found[0].What != want {
		t.Errorf("expected one CA-22 at line 3 with %q, got %v", want, findingTuples(found))
	}
}

func TestCA22RepositoryAndBootstrapImportingMechanismPass(t *testing.T) {
	root := cleanCopy(t, mechanismBuffer(""))
	plant(t, root, map[string]string{
		"internal/infrastructure/repositories/buffered.go": "package repositories\n\nimport _ \"fixture/internal/infrastructure/writebehind\"\n",
		"internal/bootstrap/buffered.go":                   "package bootstrap\n\nimport _ \"fixture/internal/infrastructure/writebehind\"\n",
	})
	found := runAllWith(t, root, mechanismConfig())
	if len(found) != 0 {
		t.Errorf("expected no findings, got %v", findingTuples(found))
	}
}
