# Go

What `SKILL.md` Step 0 promises for this language. Rule text and severities stay in
`references/rules.md`; this file only supplies the Go-specific mechanics.

## Ring directories

Entry point is `cmd/<app>/main.go`; everything else lives under `internal/` (Go's own visibility
boundary already gives the layer map teeth: nothing outside this module can import `internal/`).
Go package names cannot contain `_` or `-`, so ring directory names are single lowercase words:
`usecases` (not `use_cases`), `interfaces`, `infrastructure`, `bootstrap`, `utils`.

| Ring | Directory | Notes |
|---|---|---|
| utils | `internal/utils/` | stdlib only, one category per file |
| domain | `internal/domain/entities/`, `internal/domain/identity/`, `internal/domain/errors/` | what stays true without this service, with the guards that keep it valid (CA-20); no `rules/` grab-bag |
| usecases | `internal/usecases/<feature>/`, `internal/usecases/<feature>/policies/`, `internal/usecases/ports/`, `internal/usecases/dto/` | a feature package holds only its interactors (verb-first `<Verb><Object>`, or `*Coordinator` for a stateful interactor with several entry methods); the pure policies (no IO) they compose live in its `policies` sub-package, named for their role noun (`*Renderer`, `*Fuser`, `*Rules`…) — CA-23 enforces the split; cross-cutting interactors at the root; ports own the records crossing them |
| interfaces | `internal/interfaces/http/handlers/` (or `cli/`, `grpc/`…), `internal/interfaces/scheduling/` (triggers: `<Thing>Timer`/`<Thing>Consumer`) | sibling of infrastructure; every driving adapter, triggers included (CA-17) |
| infrastructure | `internal/infrastructure/providers/`, `internal/infrastructure/repositories/`, generated dirs, declared mechanism dirs, the settings file | sibling of interfaces; nothing else lives here (CA-22) |
| bootstrap | `internal/bootstrap/` | `wire.go` (`ContainerBuilder.Wire()`) + `Container` (`Start`/`Close`) + `Server` |
| main | `cmd/<app>/main.go` | entry point; the one free-function exemption besides `utils/` and constructors |

Outside the rings (`references/rules.md` §Scope): the checks scan `SrcRoot` (`internal/`) only. A
tool that runs no use case of the core — `cmd/migrate/main.go` calling the migration library, a
generator under `tools/`, the `migrations/` SQL files — is an outsider: it imports the libraries it
needs directly and gets no port, provider, builder or placement row. `cmd/<app>/main.go` of an app
that runs the core's use cases stays the thin entry point of the table above.

Test-only fakes live in `internal/testsupport/` — not a ring, `IgnoredTopDirs` in Config, exempt
from every hand-written check (CA-19 covers it a different way: the compiler, since
`internal/testsupport` is built as part of `go build ./...`/`go test ./...`).

## Idiom mapping

| Concept | Go spelling |
|---|---|
| Component | a struct + methods |
| Constructor DI | `func NewX(deps...) *X`, or bare `New` when the package has one primary type (`log.New`); a small value type by value; fields **unexported** |
| Port (interface) | an `interface` declared in `usecases/ports/<name>.go`. Go idiom prefers **consumer-side** interfaces (declared next to the code that calls them, not next to the implementation) — ports living in `usecases/ports` already ARE the consumer side, so this is consistent with, not a deviation from, normal Go style |
| Named immutable record | a struct returned **by value**, unexported-or-plain fields, no tuple-ish multi-return beyond `(T, error)` |
| Entity behaviour (CA-20) | a method on the entity struct, value receiver (`func (v CourseVersion) IsRetired() bool`, `func (v CourseVersion) AssertOpen() error`); a value object is a struct with unexported fields built by `NewX(...) (X, error)`, which checks the invariant. Never a `usecases/*/policies` type other features import |
| Domain error (CA-20) | `internal/domain/errors/`: a typed error (`type VersionRetiredError struct{ VersionID string }` with `Error() string`), not a package-level `errors.New` var (CA-06 Go form bans a non-constant package `var`); no HTTP status; the handler maps it with `errors.As` (`409`) |
| CA-11 Go form | a port method returns at most `(T, error)`, or `T`, or `error` alone — more than one non-error result fails |
| Null Object | a zero-size struct (`type NoX struct{}`) implementing the port, declared beside it |
| Lifecycle pair | `Open(ctx context.Context) error` / `Close(ctx context.Context) error` on every provider; a no-op `Open` if the client is lazy |
| Settings | a plain struct parsed from env **only** in `infrastructure/` (the settings file itself), `bootstrap/`, and `cmd/` — `NewSettingsFromEnv()` is a constructor (CA-06 exempt by name), the three env-parsing helpers it calls are METHODS on a zero-size `envReader`, never package-level functions (a package-level `func envInt(...)` would itself be a CA-06 violation — see the template's `internal/infrastructure/settings.go`) |
| Handler / controller | a struct taking interactors through `NewX(...)`, exposing `Register(mux *http.ServeMux)` |
| Composition root | `ContainerBuilder.Wire() *Container` (a plain **method**, no I/O, no goroutine) + `Container.Start(ctx) error` (probe through a port, open providers in boot order) + `Container.Close(ctx) error` (reverse order, idempotent) |
| Atomic write set / unit of work (CA-27) | a port method named for the business write set (`TrackCourseContent(ctx, req) (Result, error)`) whose adapter begins, commits and rolls back the transaction; a read-dependent write set is a `{Work}UnitOfWork` port, `Run(ctx context.Context, work func(ctx context.Context, stores {Work}Stores) error) error`, the stores bound to the transaction by the adapter. No driver transaction type (`*sql.Tx`, `mongo.Session`) in any port signature: Go imports are never type-only, so CA-02 already catches it. A store conflict is a sentinel or typed error in `usecases/errors` (callers match with `errors.Is`/`errors.As`) |
| Saga runner (CA-28) | `internal/utils/saga.go` (shipped by the template, with `saga_test.go`): `utils.NewSagaRunner(compensationRetry)` built in `Wire()`, injected into the saga interactor; `Run(ctx, saga, steps) (SagaOutcome, error)`, the error only a `*SagaShapeError` (malformed or misordered steps, returned before step 1). `SagaStep` is a struct with a `Kind` constant (`SagaKindCompensatable`/`SagaKindPivot`/`SagaKindRetryable`); no union type, so the shape check also rejects a compensatable step without `Compensation`, a compensation on any other kind, a nil `Action` and an unknown kind. Actions and compensations are `func(ctx context.Context) error` closures over ids and keys computed before the run; a forward retry pause ends when `ctx` is done, and compensations run under `context.WithoutCancel(ctx)`, so a cancelled request still compensates |
| Entry point | `cmd/<app>/main.go`, `func main()` |

**Why `Wire()` must be a method, not a package-level `func`:** a package-level `func Wire() *Container`
would itself trip CA-06 (no free functions outside `utils/`/constructors/`main`) — the template
and every fixture in `selftest/go/` use `func (b *ContainerBuilder) Wire() *Container` for exactly
this reason; a from-scratch mutation-check fixture that used a package-level `Wire()` produced a
spurious CA-06 finding on its own boilerplate during Part B's gate run, before this was caught.

## Registration points (RP-1…RP-8) — where they live in this repo

RP-1…RP-6 and RP-8 live in ONE place: `DefaultConfig()` in `tools/archcheck/checks/config.go`.

| Id | Config field(s) |
|---|---|
| RP-1 | `Config.SrcRoot`, `Config.ArchRings`, `Config.IgnoredTopDirs` |
| RP-2 | `Config.ThirdPartyAllow` (per ring: `[]ThirdPartyAllowEntry{Module, Reason, Owner}`) + `Config.ThirdPartyAllowEverywhere` (every ring incl. utils; default `github.com/google/uuid`; criteria in `references/enforcement-and-hooks.md`) |
| RP-3 | `Config.ArchExceptions` (`[]ArchException{Rule, Path, Reason, Owner}`); the CLI (`RunAll`) and `TestArchitecture` (`ArchTestFailures`) both apply them, so a FAIL-level exception passes both; `TestArchitecture/RP-3` also fails on a stale exception (matches no finding), like the CLI and the other kits |
| RP-4 | `Config.BaselineFile` |
| RP-5 | `Config.WiringModule` |
| RP-6 | `Config.GeneratedDirs` |
| RP-7 | `Placements` in `archcheck.json` at the repo root, loaded by `ProjectConfig()` (CA-23; kit default empty = not adopted) |
| RP-8 | mechanism dir: `Config.MechanismDirs` (JSON `mechanism_dirs`, relative to `SrcRoot`, default empty). Forgotten → the files there are CA-22 loose files; stale → CA-22 "matches no source file"; invalid (not strictly under `infrastructure/`, overlapping providers/, repositories/, a generated dir or the settings module, or a duplicate) → CA-22 config finding at line 0 |

Exception: CA-23's `Placements` table lives in `archcheck.json` at the repo root (auto-loaded by
`checks.ProjectConfig`; see CA-23 Go form), not in `DefaultConfig()`.

A project whose layout differs from the template does not edit `archcheck`'s source — it passes
`--config path/to/overrides.json` (JSON matching `Config`'s field names) to the vendored copy, or
edits `DefaultConfig()` directly after `init` copies `templates/go/` in (a project owns its copy).

## Everywhere-allowed libraries (RP-2 global)

`allowListFor(c, f)` (in `checks_importcontracts.go`) is the ONE place every third-party check
(`CheckCA02`, `CheckCA03`, `CheckCA07`) reads its allow-list from: `f`'s own per-ring
`ThirdPartyAllow` entries (plus the finer-grained `"infrastructure.repositories"` key when `f`
sits under `RepositoriesDir`) merged with `Config.ThirdPartyAllowEverywhere`. `CheckCA03` (utils)
reads ONLY `ThirdPartyAllowEverywhere` directly — not the per-ring `utils` key, which stays empty
by default — so utils ends up "stdlib + the everywhere list only," matching the Python/TS kits.
Because `--config` is unmarshalled on top of an already-populated `DefaultConfig()`, a JSON file
that replaces `thirdparty_allow` wholesale (and omits `thirdparty_allow_everywhere`) keeps the
default `github.com/google/uuid` entry in force.

**Matching semantics changed with this feature.** The per-ring allow-list used to be EXACT-match
only (`allow[imp.Path]` against a `map[string]bool`). That was too strict for a real everywhere
entry: `github.com/google/uuid` should also cover its own subpackages. `thirdPartyAllowed` now
matches by import-path PREFIX with a slash boundary — an entry `"github.com/google/uuid"` allows
that exact path and any `"github.com/google/uuid/..."` subpackage, but NOT a different package
that merely shares the text prefix (`"github.com/google/uuidx"`). This applies uniformly to BOTH
the per-ring list and the everywhere list now (there is no Go equivalent of the TS/Python kits'
"scoped package"/"subpath import" distinction — Go import paths are already fully qualified, so
prefix-with-slash-boundary is the one matching rule needed).

## §Checks

| Rule | Check function (`tools/archcheck/checks/`) | Command |
|---|---|---|
| CA-01 dependency-rule | `CheckCA01` | `go test ./... -run 'TestArchitecture/CA-01'` |
| CA-02 framework-free-core | `CheckCA02` (scope: `domain`+`usecases` only — `utils` is already covered more strictly by CA-03; see Divergences). Go imports are never type-only, so a driver transaction type in a port signature is already an import edge and fails here (CA-27); nothing to tighten, unlike the TS/Python kits | `go test ./... -run 'TestArchitecture/CA-02'` |
| CA-03 utils-at-the-bottom | `CheckCA03` | `go test ./... -run 'TestArchitecture/CA-03'` |
| CA-04 ports-owned-inward | `CheckCA04` (mechanical subset only — `usecases` importing `infrastructure` directly; a strict subset of CA-01, so it always co-fires with it, same as the Python kit's own note) | `go test ./... -run 'TestArchitecture/CA-04'` |
| CA-05 constructor-injection | `CheckCA05` (heuristic: a constructor (`New`/`NewX`) calling another local `New`/`NewX`-shaped func, explicit type args unwrapped so `NewBuf[T]()` counts; "constructs no collaborator" stays review, same as every kit) | `go test ./... -run 'TestArchitecture/CA-05'` |
| CA-06 no-free-functions | `CheckCA06` (Go form below) | `go test ./... -run 'TestArchitecture/CA-06'` |
| CA-07 providers-and-repositories | `CheckCA07` (settings import, third-party driver import, and a sibling repository: a file under `<RepositoriesDir>/<a>/` importing `<RepositoriesDir>/<b>/…`, b≠a → "repository `<a>` imports sibling repository `<b>`"; the `RepositoriesDir` root package is shared — neither side of a sibling pair, never flagged) | `go test ./... -run 'TestArchitecture/CA-07'` |
| CA-08 config-as-values | `CheckCA08` | `go test ./... -run 'TestArchitecture/CA-08'` |
| CA-09 no-service-locator | `CheckCA09` (grep patterns over raw lines; the `context.WithValue(` pattern is reported as **REVIEW** not FAIL — see Divergences) | `go test ./... -run 'TestArchitecture/CA-09'` |
| CA-10 fail-loud-boot | `CheckCA10` (Go form below) | `go test ./... -run 'TestArchitecture/CA-10'` |
| CA-11 named-port-shapes | `CheckCA11` (Go form: >1 non-error result) | `go test ./... -run 'TestArchitecture/CA-11'` |
| CA-12 read-ports-directly | `CheckCA12` (Go form below) | `go test ./... -run 'TestArchitecture/CA-12'` |
| CA-13 null-object-not-null | `CheckCA13` (Go form, limited — see Not mechanically checkable) | `go test ./... -run 'TestArchitecture/CA-13'` |
| CA-14 probe-through-ports | `CheckCA14` (name-based derived guard set) | `go test ./... -run 'TestArchitecture/CA-14'` |
| CA-15 composition-root-wires | `CheckCA15` (Go form below) | `go test ./... -run 'TestArchitecture/CA-15'` |
| CA-16 handlers-take-interactors | `CheckCA16` | `go test ./... -run 'TestArchitecture/CA-16'` |
| CA-17 triggers-outside-use-cases | `CheckCA17` (Go form below) | `go test ./... -run 'TestArchitecture/CA-17'` |
| CA-18 queries-outside-code (recommended) | `CheckCA18` — returns `nil` (n/a, never FAIL) unless `Config.QueriesDir` is set. It judges only the packages that can run SQL: every file of a directory in which some file imports a library that runs SQL text (`Config.SQLDriverImports`, import-path prefixes matched on a path segment; default `database/sql`, `github.com/jackc/pgx`, `github.com/jmoiron/sqlx`, `gorm.io/gorm`, `github.com/pressly/goose`) or a package under `Config.GeneratedDirs`, any import form (blank and dot included). A project's `sql_driver_imports` replaces the list. Not seen: a statement kept in a package that imports neither and handed to another package's method that takes SQL text (such a method is a review finding) | `go test ./... -run 'TestArchitecture/CA-18'` |
| CA-19 support-helpers-typechecked (recommended) | not a separate check — `go vet ./...` + `go build ./...` (which includes `internal/testsupport`, imported by the tests in `internal/usecases/<feature>` and `internal/bootstrap`) already fails on a fake's constructor-arity drift, since Go's compiler enforces argument counts/types at every call site, including test files | `go build ./... && go vet ./...` |
| CA-20 domain-holds-enterprise-knowledge | review, both directions — (1) list domain classes with their consumers: a class consumed by one feature only is a finding; (2) list `usecases/*/policies` classes imported by three or more features whose inputs are domain types only: a candidate entity rule (no check function, no cheap mechanical proof) | (no check function) |
| CA-21 adapters-take-data-not-policy | `CheckCA21` (Go form below) | `go test ./... -run 'TestArchitecture/CA-21'` |
| CA-22 infrastructure-holds-only-adapters | `CheckCA22` (Go form below) | `go test ./... -run 'TestArchitecture/CA-22'` |
| CA-23 placement-manifest | `CheckCA23` (Go form below) — returns `nil` (N/A, never FAIL) unless `Config.Placements` is set; kit default empty, the template's `archcheck.json` fills it, so `init` starts adopted | `go test ./... -run 'TestArchitecture/CA-23'` |
| CA-24 sources-are-tracked (recommended) | `CheckCA24` (`checks_sources_tracked.go`) — one `git check-ignore --stdin -v` in the repo root over every hand-written `.go` file Ctx parses (SrcRoot + CmdDir) plus `go.mod`/`go.sum`/`Dockerfile` when present; exit 0 → one finding per ignored path naming `<source>:<line>:<pattern>` (a `!pattern` re-include is skipped), 1 → none, else one `.gitignore` finding "git check-ignore failed (exit <n>): <stderr>"; only untracked files are caught; N/A (`SourcesTrackedApplicable`) when git is not on PATH or the root is not inside a git work tree | `go test ./... -run 'TestArchitecture/CA-24'` |
| CA-25 named-predicates-over-negated-compounds (recommended) | `CheckCA25` (`checks_named_predicates.go`) — `*ast.UnaryExpr{Op: token.NOT}` whose operand, parens unwrapped, is an `&&`/`||` `*ast.BinaryExpr`, in every hand-written file; De Morgan (`!a \|\| !b`) and simple mixes (`n < m && !s`) are not flagged; on by default, `NegatedCompoundCheck: false` (`negated_compound_check`) → N/A | `go test ./... -run 'TestArchitecture/CA-25'` |
| CA-26 function-examples (recommended) | review-only — inspect by reading; no checker yet. Idiom: a `// Example:` line in the doc comment showing the call with its arguments and the result it returns, or an `ExampleXxx` test function in the package ending in `// Output:` (run by `go test`, so a pure one stays honest); a function with no results shows no return; interface methods included | (no check function) |
| CA-27 atomic-write-sets | review — no check function. CA-02 catches the loudest symptom (a driver transaction type imported into a port) | (no check function) |
| CA-28 sagas-span-stores | review — no check function. The runner's own shape check rejects a malformed or misordered saga before any step runs; the template's `internal/utils/saga_test.go` covers the runner | (no check function) |
| CA-29 one-composition-root-per-app | review + behaviour tests — no check function yet. Review: `go list -deps ./cmd/<app>` lists the entry point's closure; another app's builder, container or boot package in it fails. Idiom: one `cmd/<app>/main.go` per app, `internal/bootstrap/<app>_container_builder.go` each implementing `ContainerBuilder[C AppContainer]`, shared wiring in `<feature>_factory.go`. Tests: `references/multiple-apps.md` step 8; the real-process one builds the binary and runs it with `cmd.Dir` a temp dir | (no check function) |
| CA-30 no-flag-arguments (recommended) | `CheckCA30` (`checks_flag_arguments.go`) — every `*ast.FuncDecl` (function or method) and every method of an interface type declaration, in every hand-written file: one finding per parameter whose type is `bool`, `*bool` or `...bool`, at the function's line, what "`<function>` takes the boolean parameter `<parameter>`" (`Type.Method` for a method and for an interface method; an unnamed or `_` parameter is named by its position, `#2`). A result, a struct field, `[]bool`, a named type, a func-typed parameter that takes a bool and a function literal are not flagged; on by default, `FlagArgumentCheck: false` (`flag_argument_check`) → N/A | `go test ./... -run 'TestArchitecture/CA-30'` |
| CA-31 no-scaffolding-tests (recommended) | review-only — a pass over the tests once a change is finished, never while it is written: a test that only shows something was built, wired or passed along, a test of a test double or helper itself, and a test that a fake and the real adapter agree are deleted with what they leave unused. No checker: whether a test guards a decision is a judgement | — |

Everything else in `rules.md` for each rule (the "why", the smell, the full fix) is prose; the
table above is the mechanical half only.

## The checker itself: stdlib-only, split main/library

`tools/archcheck/` is TWO packages, not one:

- `tools/archcheck/checks/` — a plain library package (`package checks`): `Config`, `Ctx`,
  `Finding`, every `CheckCA*`/`CheckRP*` function, `RunAll`, `SmellScan`, report/baseline/exception
  machinery. Only `go/ast`, `go/parser`, `go/token` (plus generic stdlib: `regexp`, `sort`,
  `strings`, `os`, `path/filepath`) — no `golang.org/x/tools`, no third-party module, exactly as
  specified.
- `tools/archcheck/main.go` — a thin `package main` CLI that imports `checks` and wires up flags.

**Why the split, and not one `package main`:** Go forbids importing a package literally declared
`package main` from anywhere else. `selftest/go/` is a SEPARATE Go module (its own `go.mod`, a
`replace` directive pointing at `../../templates/go`) — exactly like the Python kit's
`sys.path.insert` and the TS kit's relative import let their selftests reach the checks code
without copying it. Splitting the CLI from the library is the Go-idiomatic way to get the same
property: `go run ./tools/archcheck --root .` still works (that directory is still `package main`),
and `selftest/go` imports `example.com/app/tools/archcheck/checks` directly. `templates/go/tools/archcheck/checks/archcheck_test.go`
is the project's own arch test, living inside the library package for the same reason.

## Arch test command

```sh
go test ./tools/archcheck/... -run TestArchitecture
```

Full suite (what every commit runs): `go build ./... && go vet ./... && go test ./...`. Every
mechanical check re-parses the AST fresh from `go/parser` on every run — no cache to go stale.

Audit a repo directly, no vendoring, no `go.mod` edits to the target:

```sh
cd ~/.claude/skills/clean-arch/templates/go
go run ./tools/archcheck --root /path/to/repo
go run ./tools/archcheck --root /path/to/repo --config overrides.json --format json
```

Inside a project that vendored `templates/go/tools/archcheck/`:

```sh
go run ./tools/archcheck --root .
```

## Module path resolution

`Ctx` reads the TARGET repo's own `go.mod` `module` line (not this skill's) to map an import path
back to a ring: `<module>/<SrcRoot>/<ring-top-dir>/...` → ring name. `Config.ModulePathOverride`
skips the `go.mod` read for a target that has none yet (a fixture, or a `--root` pointed at a
subtree) — every `selftest/go/fixtures/*` has its own throwaway `go.mod` (`module fixture`) instead,
since a real `go.mod` is simpler than threading an override through the CLI, and the checker only
**parses** (`go/parser`), never builds, so the module never needs to actually resolve or compile.

## CA-06 in Go form

A package-level `func` outside `utils/` is legal ONLY as `main` (in `cmd/`) or a constructor
matching `^New([A-Z]\w*)?$` — bare `New` (Go convention: `pkg.New` when the package has one primary
type) or `NewX`; `Newfoo`, `Newer`, `new`, `New_` do not match. The same name set drives CA-05 and
the smell scan. A pure value-constructor file (typed log fields `log.String`, `log.Err`) takes one
RP-3 exception scoped to that file (reason + owner), never a widened rule. `init()` is FAIL **outside `cmd/`** — a boot-order surprise that also
undermines CA-15's two-phase boot if it lands in `bootstrap/` or a provider. A package-level `var`
holding anything other than a sentinel `errors.New(...)`/`fmt.Errorf(...)` call is FAIL (mutable or
non-trivial package state); `const` declarations are never scanned (Go's `const` is a compile-time
value by construction — there is no non-constant `const` to catch).

## CA-09 Go spellings

`context.WithValue(`, `ServiceLocator`, `sync.OnceValue(...).*[Cc]lient` (a lazily-initialized
package-level client held behind `sync.OnceValue`) — grepped over raw source lines,
`Config.ServiceLocatorPatterns`. **`context.WithValue(` is reported as REVIEW, not FAIL** — see
Divergences below; a real-code scan is what surfaced this and the fix is deliberate, not an
oversight.

## CA-10 Go form

Two shapes:

- A build-tag stub: a file under `internal/` whose leading (pre-`package`) comment block contains
  a `//go:build` constraint with a `!` (negation) anywhere in the expression — a fake
  implementation swapped in when a tag is ABSENT. Reported as **REVIEW**, not FAIL: Go's compiler
  already turns a genuinely missing module into a build error, so the only remaining risk is a
  DELIBERATE degraded-mode stub, which needs a human to judge whether the product actually
  specified that mode (rules.md's own Fix line: "unless the product explicitly specifies one").
- `recover()` inside `bootstrap/` — FAIL. Swallowing a boot error is the one shape Go's compiler
  cannot catch for you (a `recover()` is perfectly valid Go anywhere else).

## CA-11 Go form

Every method on an `interface` type declared directly under `usecases/ports/` is scanned
(`go/ast.InterfaceType`, `FuncType.Results`). A result whose type is the bare identifier `error`
does not count toward the limit; every other result does (by name count, so `(a, b int)` counts as
two). More than one non-error result fails — this also naturally allows the two idiomatic Go
return shapes rules.md itself calls out: `(T, error)` and a bare `T` or `error`.

## CA-12 Go form

A type assertion to an ANONYMOUS interface with a two-armed `if`/`else` and a comma-ok form:

```go
if v, ok := x.(interface{ Foo() T }); ok {
    return v.Foo()
} else {
    return defaultValue
}
```

Detected structurally (`*ast.IfStmt` with both `Init` — an `*ast.AssignStmt` whose RHS is an
`*ast.TypeAssertExpr` — and `Else`, and the asserted type is an `*ast.InterfaceType` literal, not a
named type), scoped to `Config.ContractOwningRings` (`domain`, `usecases`, `bootstrap`). Matching a
NAMED interface (`x.(SomeInterface)`) is legal — CA-12 is specifically about hedging on an
UNNAMED, ad-hoc contract instead of declaring the member on the port you already own.

## CA-13 Go form — limited, and why

Scope: `domain`, `usecases`, `interfaces`, `bootstrap` (`Config.NullableCollaboratorRings`), same
as every other kit. The check catches ONE concrete shape: a nil comparison on a field read through
the method RECEIVER —

```go
func (t *Thing) Run() {
    if t.notifier != nil {   // <- flagged: t.notifier is a field on the receiver t
        t.notifier.Notify()
    }
}
```

**What it does NOT catch** (see "Not mechanically checkable" below): a nilable CONSTRUCTOR
PARAMETER compared before ever being assigned to a field. Both are the same rule, but only the
field-on-receiver shape is checkable without `go/types` + full module resolution (which this
stdlib-only tool deliberately does not attempt — see the next section).

## CA-14 Go form

A derived, name-based survivor set, exactly as `rules.md` specifies: every EXPORTED method on a
struct under `infrastructure/providers/` (`providerMethods`), minus every method name any
`interface` under `usecases/ports/` declares (`portMethods`), minus `Config.LifecycleMethods`
(`Open`, `Close`). Any call to a survivor's name (`x.Survivor(...)`, matched by selector name only,
not by receiver type) found anywhere under `bootstrap/` fails. Name-only matching means a
coincidental name collision between an unrelated provider method and a bootstrap call to something
else entirely could theoretically false-positive — accepted, same trade-off `rules.md` itself
documents for this rule ("a derived guard set… so a rename cannot silently hollow it out").

## CA-15 Go form

The wiring module (`Config.WiringModule`, default `internal/bootstrap/wire.go`) may not contain:

- a call whose method name (selector) is `Open`, `Ping`, `Connect`, `Dial`, or `Start` — matched by
  NAME only (so `container.Start()` calling itself recursively would also trip this; in practice
  the wiring file has no reason to call anything named `Start` at all)
- `http.Get(...)` specifically (package-qualified, since `Get` alone is too common a method name to
  ban everywhere)
- a `go` statement (goroutine) anywhere in the file

Scope is the file named by `Config.WiringModule` plus every file under `Config.FactoriesDir`
(default `bootstrap/factories`, relative to `SrcRoot`) — a feature factory is the builder split by
feature, so a `net.Dial` in a factory method fails like one in `Wire()`. Not the whole `bootstrap/`
ring: `Server.Run` (also in `bootstrap/`) legitimately spawns a goroutine to serve HTTP while the
main goroutine watches `ctx.Done()`, and flagging that would be a false positive on the template's
OWN code.

## CA-17 Go form

Two shapes, both scoped to `usecases/`:

- `for {}` — no `Cond`, `Init`, or `Post` clause — whose body WAITS ON THE CLOCK OR THE WORLD:
  `time.Sleep(...)`, `time.After(...)`, `time.Tick(...)`, a receive from a `.C` ticker/timer
  channel (`<-t.C`), `<-ctx.Done()`, or any `select` statement anywhere in the body. `break`/
  `return` no longer exempts a loop — a daemon that breaks on a stop flag is still a daemon
  (rules.md CA-17 Tripwire; the earlier shape exempted any loop with its own `break`, which let
  exactly that daemon through). A synchronous `for {}` with no wait signal (a greedy match/scan
  loop, `break` or not) stays legal and is not flagged. The body scan (`loopBodyWaits`) does not
  descend into a nested `*ast.FuncLit` (closure) body, so a loop that merely constructs a callback
  which itself waits is not miscredited to the outer loop.
- `time.Tick(...)` / `time.NewTicker(...)` — package-qualified call, anywhere under `usecases/`
  (this shape is independent of the loop-body scan above; it fires even outside a `for {}`).

Fix: the loop/ticker is a trigger — a driving adapter in `interfaces/<trigger>/` (e.g.
`internal/interfaces/scheduling/`), named `<Thing>Timer` / `<Thing>Consumer`, owning start/stop/
interval and calling the interactor's `Tick()` inward. Not a `*Driver` in `infrastructure/`: a
loose file there sits outside every import contract (CA-22).

## CA-21 Go form

Scope: every file in the `infrastructure` ring. With CA-22 that is only `Config.ProvidersDir`,
`Config.RepositoriesDir`, `Config.MechanismDirs`, generated dirs (already excluded at load) and the settings file; there
is no driver exemption any more — triggers live in `interfaces/<trigger>/`. For each import in
scope that resolves to the `usecases` ring (`Ctx.RingOfImport`), it must match — by exact path or
`/`-boundary prefix, same matching rule as RP-2's `thirdPartyAllowed` — one of four contract sub-packages: `Config.PortsDir`
(`usecases/ports`), `Config.DtoDir` (`usecases/dto`), `Config.ErrorsDir` (`usecases/errors`),
`Config.ConfigDir` (`usecases/config`). Any other `usecases` import (the root `usecases` package,
a feature package under `usecases/<feature>/`, its `usecases/<feature>/policies/` sub-package, or any
future sub-package outside the four) fails — the ring match is a path prefix, so nesting depth never
hides a policy (selftest fixture `ca21_adapter_imports_nested_policy`).
`DtoDir`/`ErrorsDir`/`ConfigDir` need not exist on disk — the template ships none of the last two
yet, so the check simply never matches that prefix; a project adopts them by creating the package
at the configured path, no check-side change needed.

## CA-22 Go form

Every hand-written file in the `infrastructure` ring (`Ctx.FilesInRing`, so `_test.go` and
generated dirs are already out) must sit under `Config.ProvidersDir/`, `Config.RepositoriesDir/`,
a `Config.GeneratedDirs` or `Config.MechanismDirs` entry, or be the settings module: `Config.SettingsPackage + "/settings.go"`
(the same file CA-08 exempts), or any file directly in `Config.SettingsPackage` when that package
is its own sub-directory rather than the infrastructure root. Anything else fails, one finding per
file (line 1). Fix: move it — lifecycle/SDK → `providers/`, implements a port over a provider →
`repositories/`, triggers a use case → `interfaces/<trigger>/`, tech-agnostic machinery shared by
repositories → a declared mechanism dir (`MechanismDirs`). An adapter needing another store's
capability → a narrow interface owned by the consumer, satisfied structurally by the concrete
repository, wired in bootstrap — never an import of it. D: chat-v2 had three loose files there,
one explicitly to dodge "providers may not import repositories".

`Config.MechanismDirs` (JSON `mechanism_dirs`, relative to `SrcRoot`, default empty; RP-8) declares
tech-agnostic machinery repositories compose (e.g. `infrastructure/writebehind`). The widening
carries its own tripwires, same rule id (`checks_infrastructure_mechanism_dirs.go`):
- entry validation: an entry not strictly under the infrastructure ring path, equal to / containing /
  contained by `ProvidersDir`, `RepositoriesDir`, a `GeneratedDirs` entry or the settings module, or
  a duplicate → config finding at line 0 (`mechanism dir `<dir>` must be a sub-dir of infrastructure/
  disjoint from providers/, repositories/ and generated dirs`). A rejected entry widens nothing, so
  `["infrastructure"]` cannot switch the loose-file check off.
- stdlib-only: a file there importing a third-party package (`!Ctx.IsProjectImport` and not
  `IsStdlib`) not on `ThirdPartyAllowEverywhere` fails (`… imports third-party `<pkg>`; a mechanism is
  stdlib-only`); the per-ring `ThirdPartyAllow` lists do not apply.
- no project knowledge: a project import outside the `utils` ring and its own dir fails, one finding
  per import, naming the import.
- only repositories compose a mechanism: a file under `ProvidersDir` importing a mechanism package
  fails (`provider imports mechanism `<dir>`; only repositories compose a mechanism`); `bootstrap`
  may import it to wire it. Generated dirs are never loaded, so this rule cannot see them.
- a declared dir with no file (`Ctx.FilesUnderRel`) fails at line 0.

Fix: the store/entity/port knowledge goes into a repository under `repositories/` that composes the
mechanism; SDK/driver use goes into a provider.

## CA-23 Go form

Config: `Config.Placements []Placement{Glob, Role, TypeNames}` (JSON `placements` /
`glob`, `role`, `type_names`) and `Config.BannedTypeSuffixes` (JSON `banned_type_suffixes`,
default `["Driver", "Scheduler"]`). `Glob` is relative to `Config.SrcRoot` (like every other
kit path except `WiringModule`/`CmdDir`/`BaselineFile`) — write `domain/*.go`, not `internal/domain/*.go`; `*`/`?`/`[..]` never
cross `/` (stdlib `path.Match` per segment), a whole `**` segment spans zero or more directories
(`checks.GlobMatch`). `TypeNames` is an RE2 regex anchored as a fullmatch; empty = names
unchecked. Scope: every file of `Ctx.Files()` under `SrcRoot` (generated dirs and `_test.go`
already out at load; `IgnoredTopDirs` such as `testsupport` are IN — they are hand-written too).
Each file takes the FIRST placement whose glob matches, so order rows most-specific first.

| Sub-check | Fires on | Fix |
|---|---|---|
| (a) | a file matching no placement | no placement matches — find the row in the project's placement table; if none fits, STOP and ask. Never add a broad pattern to make this pass |
| (b) | an exported top-level `type` whose name does not fullmatch its placement's `TypeNames` | rename it or move it to the directory its role belongs in |
| (c) | any top-level `type` (exported or not) ending in a `BannedTypeSuffixes` entry | a loop that fires a use case is a `*Timer`/`*Consumer` in `interfaces/<trigger>/` |
| (d) | a placement matching no file | delete the dead placement |

Where the table lives: `DefaultConfig().Placements` is EMPTY, so auditing a foreign repo
(`--root X`, no `archcheck.json` there) reports `N/A CA-23 not adopted`. The template ships
`archcheck.json` at its root with its table; `checks.ProjectConfig(root)` = `DefaultConfig()`
overlaid with `<root>/archcheck.json` when present. The CLI uses it whenever `--config` is not
given (`--config` replaces the auto-load, overlaying `DefaultConfig()` alone), and the template's
`TestArchitecture` uses it too, so `init` starts adopted and green. The template table: one row
per directory (`usecases/dto/*.go` → `…(Request|Response)`, `infrastructure/providers/*/*.go` →
`…(Provider|Row)`, `infrastructure/repositories/*/*.go` → `…Repository`,
`interfaces/http/handlers/*.go` → `…(Handler|Request|Response)`, `testsupport/*.go` → `Fake…`),
explicit filenames at ring roots (`infrastructure/settings.go`, `bootstrap/{container,wire,server}.go`),
no catch-all. A new directory is a new row, added deliberately.

Interactors and policies get separate rows, policies first (first match wins, and `*` never
crosses `/`, so `usecases/*/*.go` alone would not see `policies/` anyway — but the more specific
row goes first by convention):

| Glob | Role | Template `type_names` (closed allow-list) |
|---|---|---|
| `usecases/*/policies/*.go` | pure policy (no IO), named for its role noun | `[A-Z][A-Za-z0-9]*Renderer` |
| `usecases/*/*.go` | interactor, verb-first `<Verb><Object>` | `Create[A-Z][A-Za-z0-9]*` |

Both lists hold ONLY the template's own verbs / role nouns. A new verb (`Reindex`, `Retrieve`…) or
role noun (`Fuser`, `Builder`, `Validator`, `Rules`…) is added to the regex deliberately, in review
— alternate it in (`(Create|Reindex)[A-Z][A-Za-z0-9]*`), never replace it with a catch-all such as
`[A-Z][A-Za-z0-9]*`. A project that ships a stateful interactor with several entry methods adds
`[A-Z][A-Za-z0-9]*Coordinator` to the interactor row then; the template has none, so it is not
listed. JSON has no comments, so the `role` strings carry the "added in review" note. As with
every row, (b) checks EXPORTED types only — `NewX` constructors are funcs and unaffected. D:
chat-v2's `use_cases/<feature>/` mixed `ReindexGame`/`RetrieveObjects` with the `RrfFuser`/
`SynonymRules` they compose, so no strict name rule could apply to either. Selftest:
`TestCA23Template*` plant a policy-named type beside the interactors, an interactor-named type in
`policies/`, and an unlisted verb / noun, each failing (b) under the template's own `ProjectConfig`. D: chat-v2 landed misplaced and
misnamed types with every gate green, because import contracts only police the folders they name
and nothing checked names; a closed-world manifest was the fix.

## Unlayered / smell-scan mode

`Ctx.HasAnyRing()` decides layered vs. smell-scan (`SKILL.md` §audit), with the SAME fix Part A
landed in the Python/TS kits: layered only when ≥2 ring top-level dirs are present under
`Config.SrcRoot`, OR exactly 1 is present AND the wiring module already exists on disk. A lone
`internal/utils/` (plus unrelated, unregistered dirs like `routes/`, `db/`) must run smell-scan
mode, not flood RP-1 findings for every unrelated directory — `selftest/go/fixtures/unlayered_lone_utils`
is this exact shape, mirroring the Python/TS regression fixture.

`SmellScan` reuses whichever mechanical checks are already unscoped (`CheckCA05`, `CheckCA09`,
`CheckCA10`), and runs a WIDENED, unscoped version of the ring-scoped ones:

- CA-06 narrows to package-level funcs whose body matches an I/O-hint regex (`os.Open`,
  `os.Getenv`, `http.Get`, `sql.Open`, `net.Dial`, `exec.Command`, …) — a plain "no free functions
  outside utils" scan would flag nearly every function in a repo with no ring structure at all,
  which is not an informative signal (mirrors the Python kit's own `_IO_HINTS` heuristic).
- CA-08 scans `os.Getenv`/`os.LookupEnv`/`os.Environ` calls anywhere (there is no
  providers/bootstrap ring yet to scope "outside" against).
- CA-12/CA-17 reuse the SAME AST-shape helpers the mechanical checks use, just called with
  `c.Files()` (every file) instead of a ring-filtered subset.

All findings are deduped before returning (`DedupeFindings`) — see the next section.

## Dedupe (Part A parity fix, present from day one in the Go kit)

`DedupeFindings` collapses findings identical on `(RuleID, Path, Line, What)`, keeping the first
occurrence. This exists because CA-09's line-by-line regex scan can match TWO patterns on the same
line (e.g. `Container.Get(app.locals.token)` matches both `\bContainer\.Get\(`-shaped and
`\bapp\.locals\b`-shaped patterns in the TS kit; the Go kit's own patterns are less prone to this
by choice, but the mechanism is identical and proven by `selftest/go/fixtures/unlayered_lone_utils`,
whose seeded line matches two Go patterns at once). Called at the end of `CheckCA09` itself and
again over the merged set in `RunAll`/`SmellScan`.

## Init mutation check

Apply this mutation, run `go test ./... -run 'TestArchitecture/CA-06'`, see it fail naming
`file:line`, then revert:

```go
// internal/usecases/greetings/create_greeting.go — add a free function outside utils/
func debugDump(x string) {
	println(x)
}
```

(CA-06 was picked because it needs no live dependency and no existing type to break — the smallest
mutation that proves the tripwire fires, same reason the Python/TS kits picked it. Verified during
Part B's gate: planting this produced `FAIL CA-06 no-free-functions internal/usecases/greetings/create_greeting.go:49`;
reverting returned the suite to green. Path updated from the flat `internal/usecases/create_greeting.go`
after the interactor moved into its own feature package, `internal/usecases/greetings/` — see
§Ring directories and the "Template reshaped to the new layer map" note below.)

## Hook commands

**Plain `.git/hooks/pre-commit`** (no framework needed):

```sh
#!/bin/sh
set -e
go build ./... && go vet ./... && go test ./... -run TestArchitecture
```

```sh
chmod +x .git/hooks/pre-commit
```

**lefthook** (if the repo already uses it):

```yaml
# lefthook.yml
pre-commit:
  commands:
    clean-arch:
      run: go test ./... -run TestArchitecture
```

**GitHub Actions job:**

```yaml
name: architecture
on: [push, pull_request]
jobs:
  arch:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v5
      - uses: actions/setup-go@v5
        with:
          go-version: "1.22"
      - run: go build ./...
      - run: go vet ./...
      - run: go test ./...
      - run: go run ./tools/archcheck --root .
```

## Audit command

```sh
go run ./tools/archcheck --root <repo-root> [--config <json>] [--format text|json] [--write-baseline]
```

Without `--config`, `<repo-root>/archcheck.json` is overlaid on `DefaultConfig()` when present.

Exit code 1 on any FAIL/finding (matches `SKILL.md` Mode: audit report shape — FAIL/REVIEW, ranked
S1→S4). Read-only; never writes except `--write-baseline`.

## Docs check

Not an architecture rule: no CA id, no baseline. Same split as `archcheck`:
`tools/docscheck/checks/` (stdlib-only library) checks the knowledge base
`references/project-docs.md` lays out; `tools/docscheck/main.go` is the CLI;
`tools/docscheck/checks/docscheck_test.go` (`TestDocs`, one subtest per check) runs it inside
`go test ./...` (`go test ./tools/docscheck/... -run TestDocs/links`).

| Check | Fails on |
|---|---|
| `required` | a missing required file or directory (`Config.RequiredFiles`, `RequiredDirs`; an empty dir needs a `.gitkeep`) |
| `agents-size` | `AGENTS.md` over `AgentsMaxLines` (150) lines |
| `reachable` | `AGENTS.md` not linking `docs/README.md` and `ARCHITECTURE.md`; a `docs/**/*.md` not reachable from `docs/README.md` through relative links (a link to a directory means its `index.md`, else `README.md`); a file in the frozen `docs/legacy/` its `index.md` does not list, or that folder without an `index.md` |
| `links` | a relative link (inline, image or reference definition; code spans and fenced blocks skipped; URLs and bare anchors ignored) in `AGENTS.md`, `CLAUDE.md`, `ARCHITECTURE.md` or `docs/**` that does not resolve; `docs/legacy/` is exempt, its `index.md` is checked |
| `generated` | a declared generated doc that is missing, whose command fails, or whose content differs from the command's stdout; a file under `docs/generated/` (besides its `README.md`) no generator declares |

Config: `DefaultConfig()` in `tools/docscheck/checks/config.go` (the project owns its copy), or
`--config <json>` overlaid on it with snake_case keys (`required_files`, `generators`, …). A
generated doc is declared as `Generators: []Generator{{Doc: "docs/generated/<name>.md", Command:
"<prints it>"}}`; the command runs under `sh -c` from the root.

```sh
go run ./tools/docscheck --root <repo> [--config <json>] [--format text|json]
```

Exit 1 on any finding, in the kit's `FAIL / what / fix` shape; `fix` carries the remediation. The
template ships its knowledge base filled for the example service, so it passes as copied.
Selftest: `selftest/go/docs_check_test.go` (the template's knowledge base is the clean fixture;
each failure mode plants one change in a temp copy).

## Not mechanically checkable, and why

- **CA-04's "port-as-parameter-type" and DTO-mapping halves** — same as every kit: no cheap
  mechanical proof that a returned value is "a DTO, not a leaked domain entity" without a type
  checker resolving both types' declarations and comparing them structurally.
- **CA-05's "constructs no collaborator" (general case)** — the heuristic only catches a `New`/`NewX`
  calling another `New`/`NewX`; a constructor building a collaborator via a composite literal
  (`&Thing{db: &Database{}}`) or a non-`NewX`-named helper is invisible to it. Flagged as review in
  every kit for the same reason: telling "a collaborator" from "a value" needs to know the field's
  role, not just its shape.
- **CA-13's nilable CONSTRUCTOR PARAMETER (as opposed to a field-on-receiver nil check)** — needs
  `go/types` to resolve which parameter got assigned to which field across a constructor body
  (`t.notifier = notifier; if notifier == nil { ... }` two lines later, or worse, several calls
  removed). `go/types` is stdlib (not `x/tools`), but making it WORK on an arbitrary target repo
  needs an `Importer` capable of resolving that repo's whole dependency graph — the exact
  "single dependency, no build step, works on any repo with no setup" property this tool is
  designed to preserve would be lost. Left as a documented gap, same category as the TS kit's own
  CA-12 "optional-chaining on a port-typed field" gap.
- **CA-17's former "own break at this nesting level" gap is now moot** — the earlier check
  (`bodyHasBreakOrReturn`) scanned the whole loop body for ANY `break`/`return` and used that to
  EXEMPT the loop, which meant a `break` belonging to a nested `switch`/`select`/inner-loop could
  be miscredited to the outer `for {}` and suppress a real finding. The rewritten check
  (`loopBodyWaits`) no longer treats `break`/`return` as exempting at all (rules.md CA-17
  Tripwire), so there is nothing left for that shape to falsely suppress. `loopBodyWaits` still
  scans the WHOLE body (not nesting-limited) for its WAIT signals, but crediting a wait found
  inside a nested `switch`/inner-loop to the outer daemon loop is the correct call, not a gap — the
  only boundary it respects is not descending into a nested `*ast.FuncLit` (closure) body.
- **CA-19** — the compiler already covers it (`go vet`/`go build`/`go test`), same as the TS kit's
  reliance on `tsc --noEmit`; no separate Go check exists.
- **CA-02's "framework-free" as applied to `utils/`** — deliberately NOT scoped there (see
  Divergences) even though `rules.md`'s prose lists `utils/` in CA-02's Scope line; CA-03 already
  bans ALL third-party imports from `utils/` (a strict superset of CA-02's allow-list check), so
  scoping CA-02 there too would only ever produce a duplicate finding, never a novel one.

## Divergences from the Python/TS kits

1. **`checks`/`main` package split** (see above) — a Go-specific consequence of "cannot import
   `package main`"; the Python kit uses `sys.path.insert`, the TS kit a relative import, neither of
   which needed a package split because neither language has this restriction.
2. **CA-02 does not scope `utils/`** — the Python kit's `check_ca_02` ALSO only scopes
   `("domain", "use_cases")` despite `rules.md`'s prose listing `utils/`; the Go kit matches the
   Python kit's ACTUAL behaviour (not its prose) for the reason above. Confirmed by reading
   `check_ca_02` directly rather than assuming the doc was authoritative.
3. **CA-09's `context.WithValue(` pattern is REVIEW, not FAIL** — found empirically during the real-code
   scan gate (`internal/app/domain/contextkey/contextkey.go` in a real service: `WithUserID`/
   `WithUserPayload` pass a plain string through `context.Context`, a completely idiomatic and
   harmless Go pattern for request-scoped values, not a service locator). The regex cannot tell
   "stashing a collaborator" from "passing a request-scoped value" without type information, so the
   Go kit downgrades this ONE pattern to REVIEW while keeping `ServiceLocator`/`sync.OnceValue`
   (which have no legitimate non-DI use) as FAIL. Neither the Python nor TS kit needed this
   downgrade because their equivalent patterns (`app.state`, `request.app`, `ctx.Value(key)` for
   Python; `app.locals`, `globalThis.x =` for TS) don't have as common a legitimate-use twin in
   those ecosystems' idiom.
4. **Fixture-per-rule isolation set is 17 rules, not all 22** — matches the Python kit's ACTUAL
   `MECHANICAL_FIXTURES` scope (12 rules: CA-01/03/05/06/09/10/11/12/13/15/16/17), not a
   22-rule ideal neither reference kit reaches either. The Go kit adds CA-02, CA-07, CA-14,
   CA-21 and CA-22 on top of the Python set (verified each is cleanly isolable — no co-firing with CA-01 —
   before adding); it omits CA-04 and CA-08 for the SAME reason the Python kit implicitly does: both
   inherently co-fire with CA-01 (CA-04: `usecases`→`infrastructure` is always also a CA-01 rank
   violation) or CA-08 (a disallowed-ring settings import is always ALSO an outward-rank import
   when the importing ring outranks `infrastructure`... and when it does not, e.g. same-ring, it
   co-fires with CA-07 instead) for any concrete example — there is no shape that triggers ONLY
   CA-04 or ONLY CA-08 to isolate.
5. **RP-3's isolation test reuses `fixtures/clean_ok`** rather than a dedicated
   `rp3_stale_exception/` directory (which the Python/TS kits each have as a separate, but
   structurally identical, fixture) — a stale exception is a property of the CONFIG passed in, not
   of the fixture tree, so a dedicated directory would be byte-identical to `clean_ok` and add
   nothing; noted here as a conscious simplification rather than an oversight.
6. **RP-4's isolation test constructs its baseline file at test-time** (`t.TempDir()`) for the
   "still-present violation is suppressed" half, rather than shipping a checked-in baseline file
   next to a fixture — the entry has to match the FRESH finding's exact `Key()` (path/line-derived
   symbol), which is more legible computed at test time than hand-maintained in a text file that
   would silently drift if the fixture's seeded violation ever moved lines.

## Real-code scan (Part B gate)

Scanned (read-only, `--format text`) four real Go services on this machine
(`~/code/flx-go`, `~/code/flx-file-service`, `~/code/analytic-dashboard/dashboard-service`,
`~/code/analytic-dashboard/monmanager-service`) — none use this skill's ring names, so all four ran
in smell-scan mode. `dashboard-service` (266 hand-written files) produced 9 findings, spot-checked
against source:

- 2× CA-05 (`NewExecuteMCPFunc`/`NewExecuteMCPLiveArtifactFunc` each construct
  `NewGamePermissionChecker(...)` inline) — true positive, textbook constructor-injection smell.
- 2× CA-06 + 2× CA-08 (`loadWSJWTPrivateKey`, `pingTrinoSQL`) — true positive, genuine package-level
  I/O-doing functions with scattered `os.Getenv` reads.
- 2× CA-09 (`context.WithValue` in `contextkey.go`) — false positive relative to the rule's INTENT
  (a plain request-scoped value, not a service locator); this is what motivated Divergence #3
  above. Downgraded to REVIEW, not silenced.
- 1× CA-17 (`time.NewTicker` in a websocket client's `writePump` goroutine) — borderline: a real
  scheduling primitive outside any documented trigger, but arguably already living in the "right"
  place for a codebase with no clean-arch ring structure at all; smell-scan mode cannot tell
  "infra-appropriate timer" from "business-logic timer masquerading as infra" without ring
  boundaries to compare against. Left as FAIL (a signal worth a human's ten seconds), message text
  fixed to stop claiming "under usecases/" when the scan is unscoped (a copy-paste artifact from
  the ring-scoped message, caught during this same spot-check).

FP rate: 0/7 among the true-positive-shaped findings; 2/9 (22%) downgraded to REVIEW as a
structurally-ambiguous shape rather than silenced or left mis-ranked as FAIL.
