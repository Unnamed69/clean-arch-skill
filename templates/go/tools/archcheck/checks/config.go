// Package archcheck is the Go kit's mechanical tripwire tool. It mirrors the Python kit
// (templates/python/tests/architecture/arch_checks.py) and the TypeScript kit
// (templates/typescript/tests/architecture/arch-checks.ts): same Config shape (registration
// points only), same CLI flags, same report/severity/baseline/exception machinery, same
// layered-vs-unlayered detection.
//
// stdlib only: go/ast, go/parser, go/token — no golang.org/x/tools, no third-party module.
package checks

// RingConfig is one ring's registration: its directory (relative to Config.SrcRoot) and its
// rank in the layer map (utils=0 .. bootstrap=4; main/cmd is the implicit entry point ring and
// has no rank — see Ctx.RingOf).
type RingConfig struct {
	Path string
	Rank int
}

// ThirdPartyAllowEntry is one RP-2 allow-list entry: a package import path a restricted ring may
// use, with a reason and an owner.
type ThirdPartyAllowEntry struct {
	Module string
	Reason string
	Owner  string
}

// ArchException is one RP-3 tolerated exception: a rule id + path[:symbol] that is allowed to
// keep violating, with a reason and an owner. A `path` may be a file or "file:symbol"; matching
// is a substring match against a finding's "path:symbol" key.
type ArchException struct {
	Rule   string
	Path   string
	Reason string
	Owner  string
}

// Placement is one CA-23 placement-manifest row: a glob (relative to Config.SrcRoot; `*` never
// crosses `/`, a whole `**` segment spans any depth), the role files there play, and a regex the
// name of every exported top-level type there must fullmatch (empty = names unchecked).
type Placement struct {
	Glob      string `json:"glob"`
	Role      string `json:"role"`
	TypeNames string `json:"type_names"`
}

// Config is the ENTIRE set of registration points (RP-1..RP-6, RP-8) for the Go kit. A project whose
// layout differs from the template does not edit archcheck's source — it passes
// `--config path/to/overrides.json` with the same key names (see lang/go.md §Registration
// points), or vendors this tool and edits Config directly.
type Config struct {
	// RP-1: the source root (relative to the repo root Ctx is built with) and the ring
	// registry. A top-level directory under SrcRoot that matches no ring's Path[0] and is not
	// in IgnoredTopDirs fails loudly (`unknown package '<x>' under <SrcRoot>`).
	SrcRoot string `json:"src_root"`

	// ModulePathOverride, when set, is used instead of reading go.mod's `module` line — for a
	// target repo audited without go.mod being resolvable (rare; go.mod is preferred).
	ModulePathOverride string `json:"module_path_override"`

	ArchRings map[string]RingConfig `json:"arch_rings"`

	// Top-level directories under SrcRoot that are neither a ring nor an unregistered package —
	// e.g. testsupport (test-only fakes, see CA-19). Never flagged by RP-1, never scanned by the
	// hand-written-code checks.
	IgnoredTopDirs []string `json:"ignored_top_dirs"`

	// Rings at the same rank that may never import each other (CA-01).
	SiblingRings [][]string `json:"sibling_rings"`

	// RP-2: per-ring third-party allow-list. Empty by default — a new third-party import in a
	// restricted ring is a registration point.
	ThirdPartyAllow map[string][]ThirdPartyAllowEntry `json:"thirdparty_allow"`

	// RP-2 (global): third-party packages allowed in EVERY ring, utils included — merged into
	// each ring's own list by `allowListFor`, so a `--config` that replaces ThirdPartyAllow keeps
	// it. Criteria in references/enforcement-and-hooks.md §Everywhere-allowed libraries. Matched
	// by import-path PREFIX with a slash boundary (see `thirdPartyAllowed`), same semantics the
	// per-ring list now uses too.
	ThirdPartyAllowEverywhere []ThirdPartyAllowEntry `json:"thirdparty_allow_everywhere"`

	// RP-3: tolerated exceptions.
	ArchExceptions []ArchException `json:"arch_exceptions"`

	// RP-4: the ratchet baseline file (refactor mode only), relative to the repo root. Lines are
	// "RULE-ID path[:symbol]", no line numbers, `#`-comments allowed. Absent file = no ratchet.
	BaselineFile string `json:"baseline_file"`

	// RP-5: the wiring module CA-15 scans for Open/Ping/Connect/Dial/Start/http.Get calls and
	// goroutines, relative to the repo root.
	WiringModule string `json:"wiring_module"`

	// CA-15: the feature-factory directory (relative to SrcRoot) scanned like the wiring module.
	// Feature factories live here, never at the bootstrap root. Absent dir = nothing to scan.
	FactoriesDir string `json:"factories_dir"`

	// RP-6: generated-code directories (relative to SrcRoot), exempt from every hand-written
	// check.
	GeneratedDirs []string `json:"generated_dirs"`

	// CA-22: infrastructure MECHANISM dirs (relative to SrcRoot, e.g. "infrastructure/writebehind"):
	// tech-agnostic code composed by repositories only (a provider importing one fails). A file
	// here satisfies CA-22's placement but imports only stdlib, ThirdPartyAllowEverywhere and
	// utils/ (a mechanism knows no store, entity, port or SDK). An entry must sit strictly under
	// the infrastructure ring, disjoint from ProvidersDir, RepositoriesDir, GeneratedDirs and the
	// settings module, and appear once — otherwise a line-0 config finding and it widens nothing.
	// A declared dir that matches no file fails loudly. Empty by default.
	MechanismDirs []string `json:"mechanism_dirs"`

	// Sub-ring paths several checks need (relative to SrcRoot).
	ProvidersDir    string `json:"providers_dir"`
	RepositoriesDir string `json:"repositories_dir"`
	PortsDir        string `json:"ports_dir"`
	BootstrapDir    string `json:"bootstrap_dir"`
	CmdDir          string `json:"cmd_dir"` // relative to the REPO ROOT, not SrcRoot — Go's entry point lives outside internal/

	// CA-21: the use-cases sub-packages an adapter (provider/repository) may import directly —
	// the contract, never an interactor or a policy module. Mirrors PortsDir's shape; DtoDir/
	// ErrorsDir/ConfigDir need not exist on disk (a project that has none of them simply never
	// matches that prefix).
	DtoDir    string `json:"dto_dir"`
	ErrorsDir string `json:"errors_dir"`
	ConfigDir string `json:"usecases_config_dir"`

	// CA-08: the settings package's import path suffix (after the module path) and the rings
	// allowed to import it besides "ring == infrastructure && path startswith ProvidersDir/".
	SettingsPackage      string   `json:"settings_package"`
	SettingsAllowedRings []string `json:"settings_allowed_rings"`

	// CA-09: service-locator shapes, regex over raw source lines.
	ServiceLocatorPatterns []string `json:"service_locator_patterns"`

	// CA-12/CA-13 scope.
	ContractOwningRings       []string `json:"contract_owning_rings"`
	NullableCollaboratorRings []string `json:"nullable_collaborator_rings"`

	// CA-14: the provider/lifecycle method names the composition root may always call.
	LifecycleMethods []string `json:"lifecycle_methods"`

	// CA-18: SQL-looking string literal detector (word-boundary regex, case-insensitive), and
	// whether the project has adopted CA-18 at all (nil/empty QueriesDir => N/A, never FAIL —
	// same convention as the Python/TS kits).
	QueriesDir        string `json:"queries_dir"`
	SQLKeywordPattern string `json:"sql_keyword_pattern"`

	// CA-18: import-path prefixes of the libraries that run SQL text, matched on a path-segment
	// boundary. CA-18 judges only the packages in which a file imports one of them or a package
	// under GeneratedDirs. A project's config replaces the list: keep the defaults it uses and
	// add its own database library.
	SQLDriverImports []string `json:"sql_driver_imports"`

	// CA-23: the closed-world placement manifest — every hand-written file under SrcRoot matches
	// exactly one row, first match wins (empty => N/A, never FAIL, same convention as CA-18).
	// BannedTypeSuffixes applies to every top-level type, exported or not.
	Placements         []Placement `json:"placements"`
	BannedTypeSuffixes []string    `json:"banned_type_suffixes"`

	// CA-25: flag `!(a && b)` / `!(a || b)` (on by default; false => N/A).
	NegatedCompoundCheck bool `json:"negated_compound_check"`

	// CA-30: flag every `bool`, `*bool` and `...bool` parameter of a function, method or interface
	// method (on by default; false => N/A).
	FlagArgumentCheck bool `json:"flag_argument_check"`
}

// DefaultConfig is the template project's own configuration — every path below is exactly where
// templates/go/ puts that ring.
func DefaultConfig() Config {
	return Config{
		SrcRoot: "internal",
		ArchRings: map[string]RingConfig{
			"utils":          {Path: "utils", Rank: 0},
			"domain":         {Path: "domain", Rank: 1},
			"usecases":       {Path: "usecases", Rank: 2},
			"interfaces":     {Path: "interfaces", Rank: 3},
			"infrastructure": {Path: "infrastructure", Rank: 3},
			"bootstrap":      {Path: "bootstrap", Rank: 4},
		},
		IgnoredTopDirs: []string{"testsupport"},
		SiblingRings:   [][]string{{"interfaces", "infrastructure"}},
		ThirdPartyAllow: map[string][]ThirdPartyAllowEntry{
			"domain":                      {},
			"usecases":                    {},
			"interfaces":                  {},
			"infrastructure.repositories": {},
		},
		ThirdPartyAllowEverywhere: []ThirdPartyAllowEntry{
			{Module: "github.com/google/uuid", Reason: "pure UUID value type", Owner: "skill default"},
		},
		ArchExceptions:  nil,
		BaselineFile:    "arch-baseline.txt",
		WiringModule:    "internal/bootstrap/wire.go",
		FactoriesDir:    "bootstrap/factories",
		GeneratedDirs:   []string{},
		MechanismDirs:   []string{},
		ProvidersDir:    "infrastructure/providers",
		RepositoriesDir: "infrastructure/repositories",
		PortsDir:        "usecases/ports",
		BootstrapDir:    "bootstrap",
		CmdDir:          "cmd",

		DtoDir:    "usecases/dto",
		ErrorsDir: "usecases/errors",
		ConfigDir: "usecases/config",

		SettingsPackage:      "internal/infrastructure",
		SettingsAllowedRings: []string{"bootstrap"},

		ServiceLocatorPatterns: []string{
			`\bcontext\.WithValue\(`,
			`\bServiceLocator\b`,
			`\bsync\.OnceValue\b.*[Cc]lient`,
		},
		ContractOwningRings:       []string{"domain", "usecases", "bootstrap"},
		NullableCollaboratorRings: []string{"domain", "usecases", "interfaces", "bootstrap"},
		LifecycleMethods:          []string{"Open", "Close"},

		QueriesDir:        "",
		SQLKeywordPattern: `^\s*(SELECT|INSERT\s+INTO|UPDATE|DELETE\s+FROM|WITH|CREATE\s+TABLE|ALTER\s+TABLE|DROP\s+TABLE)\b`,
		SQLDriverImports: []string{
			"database/sql", "github.com/jackc/pgx", "github.com/jmoiron/sqlx", "gorm.io/gorm",
			"github.com/pressly/goose",
		},

		// CA-23 N/A by default: a foreign-repo audit must not flood. The template's own table
		// lives in its ProjectConfigFile (see ProjectConfig).
		Placements:         nil,
		BannedTypeSuffixes: []string{"Driver", "Scheduler"},

		NegatedCompoundCheck: true,
		FlagArgumentCheck:    true,
	}
}

// Severity ranks every rule id S1 (structural) .. S4 (recommended) — see references/rules.md
// §Severity. Used only to ORDER the report; every FAIL/REVIEW is still reported regardless of
// class.
var Severity = map[string]string{
	"CA-01": "S1", "CA-02": "S3", "CA-03": "S3", "CA-04": "S1", "CA-05": "S3",
	"CA-06": "S3", "CA-07": "S1", "CA-08": "S2", "CA-09": "S1", "CA-10": "S2",
	"CA-11": "S2", "CA-12": "S2", "CA-13": "S2", "CA-14": "S2", "CA-15": "S1",
	"CA-16": "S1", "CA-17": "S3", "CA-18": "S4", "CA-19": "S4",
	"CA-20": "S3", "CA-21": "S1", "CA-22": "S1", "CA-23": "S3",
	"CA-24": "S4", "CA-25": "S4", "CA-27": "S2", "CA-28": "S2", "CA-30": "S4",
	"RP-1": "S1", "RP-3": "S1", "RP-4": "S1", "RP-5": "S1",
}
