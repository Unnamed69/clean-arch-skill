// CA-18 scope: only a package that can run SQL is judged. Every file of a package in which some
// file imports a library that runs SQL text (Config.SQLDriverImports) or a package under a
// generated dir fails on a literal that starts with SQL; the same literal in a package that
// imports neither passes.
package selftest

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"example.com/app/tools/archcheck/checks"
)

// ca18Literals holds one literal per line, lines 6 to 10 of a file built by ca18File: four that start with SQL under the
// default pattern, and an outside system's event type that only looks like SQL.
const ca18Literals = `
const (
	statement = "UPDATE ticket_link SET state = 1"
	bare      = "update"
	query     = "select 1"
	cte       = "with x as (select 1) select 1"
	eventType = "update:status"
)
`

func ca18File(pkg, importLine string) string {
	return "package " + pkg + "\n\n" + importLine + "\n" + ca18Literals
}

func ca18Config() checks.Config {
	cfg := checks.DefaultConfig()
	cfg.QueriesDir = "queries"
	cfg.GeneratedDirs = []string{"infrastructure/sqlcgen"}
	return cfg
}

func ca18Lines(t *testing.T, root string, cfg checks.Config) []int {
	t.Helper()
	c, err := checks.NewCtx(root, cfg)
	if err != nil {
		t.Fatalf("NewCtx(%s): %v", root, err)
	}
	var lines []int
	for _, f := range checks.CheckCA18(c) {
		if f.RuleID != "CA-18" {
			t.Errorf("CheckCA18 returned rule %s", f.RuleID)
		}
		lines = append(lines, f.Line)
	}
	sort.Ints(lines)
	return lines
}

func sameLines(got, want []int) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestCA18JudgesOnlyFilesThatCanRunSQL(t *testing.T) {
	const file = "internal/infrastructure/providers/postgres/statements.go"
	every := []int{6, 7, 8, 9, 10}
	tests := []struct {
		name       string
		importLine string
		want       []int
	}{
		{"database/sql", `import "database/sql"`, every},
		{"the pgx module root, blank import", `import _ "github.com/jackc/pgx/v5"`, every},
		{"a package under the pgx module, named import", `import pool "github.com/jackc/pgx/v5/pgxpool"`, every},
		{"a migration tool that hands out a database handle", `import "github.com/pressly/goose/v3"`, every},
		{"the generated package, dot import", `import . "fixture/internal/infrastructure/sqlcgen"`, every},
		{"a package under the generated dir", `import "fixture/internal/infrastructure/sqlcgen/models"`, every},
		{"no import", `var _ = 0`, nil},
		{"an import that is no driver", `import "strings"`, nil},
		{"a path that only starts like the driver", `import "github.com/jackc/pgxyz"`, nil},
		{"a path that only starts like the generated dir", `import "fixture/internal/infrastructure/sqlcgenx"`, nil},
		{"a path that only ends like a driver", `import "example.com/other/sql"`, nil},
		{"a path whose last segment is a driver's", `import "example.com/x/pgx"`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := cleanCopy(t, "")
			plant(t, root, map[string]string{file: ca18File("postgres", tt.importLine)})
			if got := ca18Lines(t, root, ca18Config()); !sameLines(got, tt.want) {
				t.Errorf("CA-18 lines = %v, want %v", got, tt.want)
			}
		})
	}
}

// A project's own database library is named in sql_driver_imports; an empty list leaves only
// the generated dirs.
func TestCA18DriverListComesFromTheConfig(t *testing.T) {
	const file = "internal/infrastructure/providers/warehouse/statements.go"
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{file: ca18File("warehouse", `import "example.com/warehouse/client"`)})

	if got := ca18Lines(t, root, ca18Config()); len(got) != 0 {
		t.Errorf("default driver list: CA-18 lines = %v, want none", got)
	}
	cfg := ca18Config()
	cfg.SQLDriverImports = append(cfg.SQLDriverImports, "example.com/warehouse")
	if got := ca18Lines(t, root, cfg); !sameLines(got, []int{6, 7, 8, 9, 10}) {
		t.Errorf("with the library listed: CA-18 lines = %v, want lines 6 to 10", got)
	}

	plant(t, root, map[string]string{file: ca18File("warehouse", `import "database/sql"`)})
	cfg = ca18Config()
	cfg.SQLDriverImports = nil
	if got := ca18Lines(t, root, cfg); len(got) != 0 {
		t.Errorf("empty driver list: CA-18 lines = %v, want none", got)
	}
}

// The package is judged as a whole: a file calls the methods of a handle its package holds
// without importing the handle's package, so a literal beside a file that imports the driver is
// a finding, and the same literal in another package is not.
func TestCA18JudgesEveryFileOfAPackageThatReachesTheDatabase(t *testing.T) {
	const (
		pool    = "internal/infrastructure/providers/postgres/pool.go"
		sibling = "internal/infrastructure/providers/postgres/statements.go"
		nested  = "internal/infrastructure/providers/postgres/rows/statements.go"
		other   = "internal/infrastructure/providers/mytool/codes.go"
	)
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{
		pool:    "package postgres\n\nimport _ \"database/sql\"\n",
		sibling: ca18File("postgres", `var _ = 0`),
		nested:  ca18File("rows", `var _ = 0`),
		other:   ca18File("mytool", `var _ = 0`),
	})
	c, err := checks.NewCtx(root, ca18Config())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, f := range checks.CheckCA18(c) {
		got[f.Path]++
	}
	if want := map[string]int{sibling: 5}; !reflect.DeepEqual(got, want) {
		t.Errorf("CA-18 findings by file = %v, want %v", got, want)
	}
}

// A project names its libraries with the key sql_driver_imports of its config file.
func TestCA18DriverListIsReadFromTheProjectConfig(t *testing.T) {
	root := cleanCopy(t, "")
	config := `{"queries_dir": "queries", "sql_driver_imports": ["example.com/warehouse"]}`
	if err := os.WriteFile(filepath.Join(root, checks.ProjectConfigFile), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := checks.ProjectConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"example.com/warehouse"}; !reflect.DeepEqual(cfg.SQLDriverImports, want) {
		t.Errorf("SQLDriverImports = %v, want %v", cfg.SQLDriverImports, want)
	}
}

func TestCA18StaysNotApplicableWithoutAQueriesDir(t *testing.T) {
	root := cleanCopy(t, "")
	plant(t, root, map[string]string{
		"internal/infrastructure/providers/postgres/statements.go": ca18File("postgres", `import "database/sql"`),
	})
	cfg := ca18Config()
	cfg.QueriesDir = ""
	if got := ca18Lines(t, root, cfg); len(got) != 0 {
		t.Errorf("CA-18 lines = %v, want none (not adopted)", got)
	}
}
