# Python

What `SKILL.md` Step 0 promises for this language. Rule text and severities stay in
`references/rules.md`; this file only supplies the Python-specific mechanics.

## Ring directories

Root package is `app/` (any name is fine — set `Config.root_package`/`src_root` to match). No
rename needed for a project already shaped this way; a project with a different top package name
just needs the two `Config` fields set once.

| Ring | Directory | Notes |
|---|---|---|
| utils | `app/utils/` | stdlib only, one category per file |
| domain | `app/domain/entities/`, `app/domain/identity/`, `app/domain/errors/` | what stays true without this service, with the guards that keep it valid (CA-20); no `rules/` grab-bag |
| use_cases | `app/use_cases/<feature>/`, `app/use_cases/<feature>/policies/`, `app/use_cases/ports/`, `app/use_cases/dto/` | a feature folder holds its interactors (verb-first: `CreateGreeting`); its `policies/` subpackage holds the pure policies they compose (role noun: `GreetingRenderer`); cross-cutting interactors at the root; ports own the records crossing them |
| interfaces | `app/interfaces/http/handlers/` (or `cli/`, `grpc/`…); `app/interfaces/scheduling/` for timers / queue consumers (CA-17) | sibling of infrastructure; triggers are driving adapters like handlers |
| infrastructure | `app/infrastructure/providers/`, `app/infrastructure/repositories/`, `app/infrastructure/<mechanism>/` (declared in `Config.mechanism_dirs`), `app/infrastructure/settings.py` | sibling of interfaces; nothing else (CA-22). A mechanism is stdlib-only machinery composed by repositories only. An adapter needing another store's capability takes a narrow Protocol owned by the consumer, satisfied structurally by the concrete repository, wired in bootstrap — never an import of it |
| bootstrap | `app/bootstrap/` | `wire()` + `Container` + `Server` |
| main | `app/main.py` | entry point; the one free-function exemption besides `utils/` |

Outside the rings (`references/rules.md` §Scope): the checks scan `src_root` (`app/`) only. A tool
that runs no use case of the core — a migration runner (`migrations/`, `alembic/`), a generator or
a one-off script under `scripts/` — is an outsider: it imports the libraries it needs directly and
gets no port, provider, builder or placement row.

## Idiom mapping

| Concept | Python spelling |
|---|---|
| Port (interface) | `typing.Protocol` in `use_cases/ports/<name>.py`, `@runtime_checkable` when a test needs to assert conformance |
| Named immutable record | `@dataclass(frozen=True, slots=True)` beside the port/DTO it belongs to |
| Entity behaviour (CA-20) | a method on the entity's frozen dataclass (`def is_retired(self) -> bool`, `def assert_open(self) -> None`); a value object is a frozen dataclass that checks its invariant in `__post_init__`. Never a `use_cases/*/policies/` class other features import |
| Domain error (CA-20) | `app/domain/errors/<name>_error.py`: `class VersionRetiredError(DomainError)` (base in `domain/errors/domain_error.py`, subclass of `Exception`), no HTTP status; the handler maps it (`409`) |
| Null Object | a zero-field `@dataclass(frozen=True)` implementing the same Protocol, declared in the SAME module as the port |
| Lifecycle pair | `async def open(self) -> None` / `async def aclose(self) -> None` on every provider; no-op `open()` if the client is lazy |
| Settings | `pydantic_settings.BaseSettings` (or a stdlib `@dataclass` read from `os.environ` once) — read ONLY in `infrastructure/providers/`, `bootstrap/`, and `main.py` |
| Handler / controller | a plain class taking interactors through `__init__`, exposing `router() -> APIRouter` (or the framework's route-registration shape) |
| Composition root | `ContainerBuilder.wire() -> Container` (sync `def`, no I/O) + `Container.start()`/`Container.aclose()` (async, own the lifecycle) |
| Atomic write set / unit of work (CA-27) | a port method named for the business write set (`async def track_course_content(self, request: TrackRequest) -> TrackResult`) whose adapter opens, commits and aborts the transaction; a read-dependent write set is a `{Work}UnitOfWork` Protocol, `async def run[T](self, work: Callable[[{Work}Stores], Awaitable[T]]) -> T`, the stores bound to the session by the adapter. No driver session type in any port signature: an `if TYPE_CHECKING:` import of a driver counts for CA-02. A store conflict raises an error class in `use_cases/errors` |
| Saga runner (CA-28) | `app/utils/saga.py` (shipped by the template, with `tests/unit/utils/test_saga.py`): `SagaRunner(compensation_retry)` built in `wire()`, injected into the saga interactor; `await runner.run(saga, steps) -> SagaOutcome`. One frozen dataclass per kind (`SagaCompensatableStep` requires `compensation`, `SagaRetryableStep` requires `retry`, `SagaPivotStep`), so a compensatable step without its undo fails at construction; order is checked at run time before step 1. Actions and compensations are zero-argument async callables closing over ids and keys computed before the run; delays in seconds (`RetryPolicy((0.1, 0.4))`). Compensations run outside the caller's cancellation (`asyncio.shield`): a run cancelled mid-step still compensates, a cancel during the compensations does not stop them, and `CancelledError` is re-raised afterwards with no outcome |
| Entry point | `app/main.py`, one `def main() -> None`, called under `if __name__ == "__main__":` |

## Registration points (RP-1…RP-8) — where they live in this repo

All eight live in ONE place: the `Config` dataclass at the top of
`tests/architecture/arch_checks.py`.

| Id | Config field(s) |
|---|---|
| RP-1 | `Config.src_root`, `Config.arch_rings` |
| RP-2 | `Config.thirdparty_allow` (per ring: `[{"module", "reason", "owner"}]`) + `Config.thirdparty_allow_everywhere` (every ring incl. utils; default `pydantic`; criteria in `references/enforcement-and-hooks.md`) |
| RP-3 | `Config.arch_exceptions` (`[{"rule", "path", "reason", "owner"}]`) |
| RP-4 | `Config.baseline_file` |
| RP-5 | `Config.wiring_module` |
| RP-6 | `Config.generated_dirs` |
| RP-7 | `PROJECT_PLACEMENTS` (right below `Config`; `project_config()` puts it into `Config.placements`) + `Config.banned_type_suffixes` |
| RP-8 | `Config.mechanism_dirs` (mechanism dir, e.g. `"infrastructure/write_behind"`). Forgotten → its files are CA-22 loose modules; stale → CA-22 "matches no source file"; invalid (not strictly under `infrastructure/`, overlapping `providers_dir`/`repositories_dir`/a generated dir/the settings module, or a duplicate) → CA-22 config finding at line 0, and the entry widens nothing |

A project whose layout differs from the template does not edit `arch_checks.py` — it passes
`--config path/to/overrides.json` with the same key names, or copies `arch_checks.py` in and edits
its `Config` block directly (both are supported; the template ships the direct-edit form since a
project owns its copy after `init`).

## §Checks

| Rule | Check function (`arch_checks.py`) | Command |
|---|---|---|
| CA-01 dependency-rule | `check_ca_01` | `pytest tests/architecture -k CA-01` |
| CA-02 framework-free-core | `check_ca_02` — `if TYPE_CHECKING:` imports count: a driver type in a port couples the core with no runtime edge (CA-27) | `pytest tests/architecture -k CA-02` |
| CA-03 utils-at-the-bottom | `check_ca_03` | `pytest tests/architecture -k CA-03` |
| CA-04 ports-owned-inward | `check_ca_04` (mechanical subset only; port-as-parameter-type + DTO mapping stay review) | `pytest tests/architecture -k CA-04` |
| CA-05 constructor-injection | `check_ca_05` ("constructs no collaborator" stays review) | `pytest tests/architecture -k CA-05` |
| CA-06 no-free-functions | `check_ca_06` | `pytest tests/architecture -k CA-06` |
| CA-07 providers-and-repositories | `check_ca_07` — also: a repository never imports a sibling repository. A file in `repositories_dir/<a>/` importing a module in `repositories_dir/<b>/` (b≠a; relative and type-only imports included) fails. Files directly in `repositories_dir` belong to no store (shared): never flagged in either direction (root → `<b>`, `<a>` → root, root → root). Needing another store's capability → a narrow Protocol owned by the consumer, satisfied structurally by the concrete repository, wired in bootstrap | `pytest tests/architecture -k CA-07` |
| CA-08 config-as-values | `check_ca_08` | `pytest tests/architecture -k CA-08` |
| CA-09 no-service-locator | `check_ca_09` | `pytest tests/architecture -k CA-09` |
| CA-10 fail-loud-boot | `check_ca_10` | `pytest tests/architecture -k CA-10` |
| CA-11 named-port-shapes | `check_ca_11` | `pytest tests/architecture -k CA-11` |
| CA-12 read-ports-directly | `check_ca_12` | `pytest tests/architecture -k CA-12` |
| CA-13 null-object-not-null | `check_ca_13` | `pytest tests/architecture -k CA-13` |
| CA-14 probe-through-ports | `check_ca_14` (the "guard-set still contains the original offender" regression belongs in a PROJECT-specific test once a project has a real offender to name — see `rules.md` Tripwire hygiene) | `pytest tests/architecture -k CA-14` |
| CA-15 composition-root-wires | `check_ca_15` — the wiring module and every file under `Config.factories_dir` (default `bootstrap/factories`) | `pytest tests/architecture -k CA-15` |
| CA-16 handlers-take-interactors | `check_ca_16` | `pytest tests/architecture -k CA-16` |
| CA-17 triggers-outside-use-cases | `check_ca_17` (a `<Thing>Timer` in `app/interfaces/scheduling/` is outside its `use_cases/` scope) | `pytest tests/architecture -k CA-17` |
| CA-18 queries-outside-code (recommended) | `check_ca_18` — returns `None` (n/a, never FAIL) unless `Config.queries_dir` is set. It judges only the packages that can run SQL: every module of a directory in which some module imports a library that runs SQL text (`Config.sql_driver_imports`, dotted prefixes matched on a segment; default `sqlite3`, `psycopg`, `psycopg2`, `psycopg_pool`, `asyncpg`, `aiosqlite`, `aiomysql`, `pymysql`, `MySQLdb`, `mysql`, `sqlalchemy`) or a module under `Config.generated_dirs`, `TYPE_CHECKING` imports included. A project's `sql_driver_imports` replaces the list. Not seen: a statement kept in a package that imports neither and handed to another package's method that takes SQL text (such a method is a review finding) | `pytest tests/architecture -k CA-18` |
| CA-19 support-helpers-typechecked (recommended) | `test_ca_19_test_support_helpers_match_the_signatures_they_call` in `test_architecture.py` directly (needs mypy — NOT in `arch_checks.py`, which stays stdlib-only) | `mypy tests/support/` |
| strict typing (recommended) | a test in `test_architecture.py` running `mypy --disallow-untyped-defs --disallow-incomplete-defs app/` over the whole source root, output unfiltered, asserting exit 0 (chat-v2: `test_app_type_checks_with_every_def_annotated`). Needs mypy, so NOT in `arch_checks.py` | `mypy --disallow-untyped-defs --disallow-incomplete-defs app/` |
| CA-20 domain-holds-enterprise-knowledge | review, both directions — (1) list domain classes with their consumers: a class consumed by one feature only is a finding; (2) list `use_cases/*/policies/` classes imported by three or more features whose inputs are domain types only: a candidate entity rule (no check function, no cheap mechanical proof) | n/a — inspect `app/domain/` and the shared policies by reading |
| CA-21 adapters-take-data-not-policy | `check_ca_21` — providers/repositories/mechanism dirs may import `use_cases` only through `ports`/`dto`/`errors`/`config` | `pytest tests/architecture -k CA-21` |
| CA-22 infrastructure-holds-only-adapters | `check_ca_22` — every `.py` under `app/infrastructure/` is in `Config.providers_dir`/`repositories_dir`/`generated_dirs`/`mechanism_dirs`, is `Config.settings_module`, or is `infrastructure/__init__.py`; a `mechanism_dirs` file importing any first-party module outside `utils/` and its own dir (type-only included) or any third-party module outside `thirdparty_allow_everywhere` fails; a file under `providers_dir` or a generated dir importing a mechanism fails (only repositories compose one; bootstrap may wire it); a declared dir with no file, and an invalid entry (RP-8), fail too | `pytest tests/architecture -k CA-22` |
| CA-23 placement-manifest | `check_ca_23`. It returns `None` (N/A) when `Config.placements` is empty. Otherwise every `.py` under `src_root` (minus generated dirs) must match a row, first match wins, globs repo-root relative (`glob_regex`: `*` never crosses `/`, `**/` = zero or more dirs). Public top-level `class`/`type` names must fullmatch the row's `class_names` (`None` = not policed, `NO_CLASSES` = `(?!)`). No class anywhere may end in `banned_type_suffixes` (a leading `_` is ignored). Every row must match a file. The template's own manifest is `PROJECT_PLACEMENTS`: the pytest wrapper uses `project_config()`, and the CLI uses it only when `--root` is this project. Use cases get two rows per feature, `app/use_cases/*/policies/*.py` → `POLICY_NAME` (template: `\w+(Renderer)`) before `app/use_cases/*/*.py` → `INTERACTOR_NAME` (template: `(Create)\w+`); both are closed allow-lists holding only the template's own words, extended deliberately, in review (`\w+Coordinator`, further verbs / role nouns). A policy sub-package (`policies/<builder>/*.py`) needs its own row. | `pytest tests/architecture -k CA-23` |
| CA-24 sources-are-tracked (recommended) | `check_ca_24` — one `git check-ignore --stdin -v -z` run from the repo root over every hand-written `.py` under `src_root` (generated dirs skipped) plus the `Config.build_files` that exist (default `pyproject.toml`, `uv.lock`, `Dockerfile`). Exit 0 → one finding per ignored path (what "`<path>` is ignored by `<source>:<line>:<pattern>`"; a `!pattern` re-include is skipped); exit 1 → pass; any other exit → one `.gitignore` finding "git check-ignore failed (exit <n>): <stderr>". Only untracked files are caught (git never reports a tracked file as ignored). Returns `None` (N/A) when `git` is not on PATH or `git rev-parse --is-inside-work-tree` is not `true` | `pytest tests/architecture -k CA-24` |
| CA-25 named-predicates-over-negated-compounds (recommended) | `check_ca_25` — `ast.UnaryOp(Not, operand=ast.BoolOp)` anywhere in hand-written source (generated dirs skipped) fails: `not (a and b)`, `not (a or b)`. The De Morgan form (`not a or not b`), simple mixes (`n < m and not s`) and `not (n < m)` pass. Fix: extract a named predicate (`while not self._drained()`). On by default; `Config.negated_compound_check = False` returns `None` (N/A) | `pytest tests/architecture -k CA-25` |
| CA-26 function-examples (recommended) | `check_ca_26` — every `def`/`async def` at module level or directly in a class body (classes nest) in hand-written source (generated dirs skipped); dunder names, `@overload` stubs and defs inside a function body are skipped. Fails, at the `def` line, the first of: no docstring; no `Example:`/`Examples:` header line; no `>>>` statement after it calling the function (`...` lines joined, prompts and `# doctest:` directives stripped, a leading `await ` stripped, `ast.parse`; the call is an `ast.Call` on `Name(id=name)` or `Attribute(attr=name)`; a `@property`/`cached_property`/setter needs an `Attribute(attr=name)` access instead and skips the next item); a parameter without a default uncovered (self/cls dropped unless `@staticmethod`; keyword-only ones by keyword; the others by position or keyword, a `*starred` arg covering every positional slot; `*args` needs a positional beyond the declared ones; `**kwargs` an undeclared keyword or a `**mapping`); no expected-output line (not blank, not `>>>`/`...`) right after a covering call, unless the return annotation is literally `None`. What reads `<qualname>: no docstring` / `no Example section` / `no example call` / `uncovered parameters: a, b` / `no return sample`. On by default; `Config.function_examples_check = False` returns `None` (N/A). Companion: the template's `test_ca_26_examples_run` runs every unskipped example (doctest, in-process) | `pytest tests/architecture -k "CA-26 or ca_26"` |
| CA-27 atomic-write-sets | review — no check function. CA-02 catches the loudest symptom (a driver session type imported into a port, `TYPE_CHECKING` imports included) | n/a — review |
| CA-28 sagas-span-stores | review — no check function. The runner's own shape check rejects a misordered saga before any step runs; the template's `tests/unit/utils/test_saga.py` covers the runner | n/a — review |
| CA-29 one-composition-root-per-app | review + behaviour tests — no check function yet. Review: `python -X importtime -c "import app.main_<app>" 2>&1` lists the entry point's import closure; another app's builder, container or boot module in it fails. Idiom: `app/main_<app>.py` per app, `app/bootstrap/<app>_container_builder.py` each satisfying a `ContainerBuilder[C]` Protocol, shared wiring in `<feature>_factory.py`. Tests: `references/multiple-apps.md` step 8; the real-process one runs `subprocess.run([sys.executable, "-m", "app.main_<app>"], cwd=tmp_path, env=…)` | n/a — review |
| CA-30 no-flag-arguments (recommended) | `check_ca_30` — the defs CA-26 walks: every `def`/`async def` at module level or directly in a class body (classes nest; Protocol and ABC stubs and dunders included; defs inside a function body and lambdas never entered) in hand-written source (generated dirs skipped), minus property setters (`@x.setter`) and `@overload` stubs. One finding per boolean parameter, at the `def` line, what "`<qualname>` takes the boolean parameter `<name>`". A parameter is boolean when its annotation is `bool`, `bool \| None`, `None \| bool` or `Optional[bool]` (`typing.Optional[bool]` too), or its default is the literal `True`/`False`: positional-only, positional and keyword-only alike, and `*args`/`**kwargs` annotated `bool` (named `*flags`, `**flags`). `list[bool]`, `Callable[[bool], None]`, a result and a class field pass. On by default; `Config.flag_argument_check = False` returns `None` (N/A) | `pytest tests/architecture -k CA-30` |
| CA-31 no-scaffolding-tests (recommended) | review-only — a pass over the tests once a change is finished, never while it is written: a test that only shows something was built, wired or passed along, a test of a test double or helper itself, and a test that a fake and the real adapter agree are deleted with what they leave unused. No checker: whether a test guards a decision is a judgement | — |

Everything else in `rules.md` for each rule (the "why", the smell, the full fix) is prose; the
table above is the mechanical half only.

## Arch test command

```sh
uv run pytest tests/architecture -q
```

Full suite (what every commit runs): `uv run pytest -q`. Import contracts have no separate
command — `check_ca_01`/`04`/`07`/`08`/`16` re-parse the AST fresh on every run, so there is no
cache to go stale (the chat-v2 lesson `test_import_contracts_hold` guards against with
`lint-imports --no-cache` does not apply here — there is no cache to begin with).

Audit a repo directly, no pytest, no installed deps:

```sh
python3 tests/architecture/arch_checks.py --root <repo>
python3 tests/architecture/arch_checks.py --root <repo> --config overrides.json --format json
```

A foreign repo gets CA-23 `N/A` unless its `--config` JSON carries `"placements": [{"glob", "role",
"class_names"}, …]`. CA-24 is `N/A` when `git` is missing or the root is not inside a git
work tree; CA-25 is `N/A` when the config sets `"negated_compound_check": false`; CA-26 likewise
with `"function_examples_check": false`, and CA-30 with `"flag_argument_check": false`.

## Init mutation check

Apply this mutation, run `uv run pytest tests/architecture -k CA-06`, see it fail naming
`file:line`, then revert:

```python
# app/use_cases/greetings/create_greeting.py — add a free function outside utils/
def _debug_dump(x: str) -> None:
    print(x)
```

(CA-06 was picked because it needs no live dependency and no existing class to break — the
smallest mutation that proves the tripwire fires.)

## Hook commands

**`.pre-commit-config.yaml`** (local hook, no external repo needed):

```yaml
repos:
  - repo: local
    hooks:
      - id: clean-arch
        name: clean architecture checks
        entry: uv run pytest tests/architecture -q
        language: system
        pass_filenames: false
        always_run: true
```

**Plain `.git/hooks/pre-commit`** (no pre-commit framework):

```sh
#!/bin/sh
set -e
uv run pytest tests/architecture -q
```

```sh
chmod +x .git/hooks/pre-commit
```

**GitHub Actions job:**

```yaml
name: architecture
on: [push, pull_request]
jobs:
  arch:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: astral-sh/setup-uv@v3
      - run: uv sync
      - run: uv run pytest -q
      - run: uv run ruff check .
      - run: uv run mypy app tests/support
```

**Agent stop-gate** (`templates/hooks/arch-gate.sh`, installed per `references/enforcement-and-hooks.md` §Agent stop-gate). Set these variables at the top of the script:

```sh
SERVICE_DIR_FROM_SCRIPT=".."
GATE_CMD="uv run pytest tests/architecture -q -x --tb=short"
WATCH_REGEX='(\.py|/pyproject\.toml|/clean-arch\.json)$'
```

## Audit command

```sh
python3 tests/architecture/arch_checks.py --root <repo-root> [--config <json>] [--format text|json]
```

Exit code 1 on any FAIL (matches `SKILL.md` Mode: audit report shape — FAIL/REVIEW, ranked S1→S4).
Read-only; never writes except `--write-baseline`.

## Docs check

Not an architecture rule: no CA id, no baseline. `tests/docs/docs_check.py` (stdlib only)
checks the knowledge base `references/project-docs.md` lays out; `tests/docs/test_docs.py` runs it
inside `uv run pytest`, one test per check (`uv run pytest tests/docs -q -k links`).

| Check | Fails on |
|---|---|
| `required` | a missing required file or directory (`Config.required_files`, `required_dirs`; an empty dir needs a `.gitkeep`) |
| `agents-size` | `AGENTS.md` over `agents_max_lines` (150) lines |
| `reachable` | `AGENTS.md` not linking `docs/README.md` and `ARCHITECTURE.md`; a `docs/**/*.md` not reachable from `docs/README.md` through relative links (a link to a directory means its `index.md`, else `README.md`); a file in the frozen `docs/legacy/` its `index.md` does not list, or that folder without an `index.md` |
| `links` | a relative link (inline, image or reference definition; code spans and fenced blocks skipped; URLs and bare anchors ignored) in `AGENTS.md`, `CLAUDE.md`, `ARCHITECTURE.md` or `docs/**` that does not resolve; `docs/legacy/` is exempt, its `index.md` is checked |
| `generated` | a declared generated doc that is missing, whose command fails, or whose content differs from the command's stdout; a file under `docs/generated/` (besides its `README.md`) no generator declares |

Config: the `Config` dataclass at the top of `docs_check.py` (the project owns its copy), or
`--config <json>` with the same snake_case keys. A generated doc is declared as
`generators=(Generator("docs/generated/<name>.md", "<prints it>"),)` (JSON: `[{"doc", "command"}]`);
the command runs under the shell from the root.

```sh
python3 tests/docs/docs_check.py --root <repo> [--config <json>] [--format text|json]
```

Exit 1 on any finding, in the kit's `FAIL / what / fix` shape; `fix` carries the remediation. The
template ships its knowledge base filled for the example service, so it passes as copied.
Selftest: `selftest/python/test_docs_check.py` (the template's knowledge base is the clean fixture;
each failure mode plants one change in a temp copy).

## R3/CA-06 in Python form

A free (module-level) `def`/`async def` is legal ONLY in `app/utils/*.py`, as `main()` in
`app/main.py`, and inside `Config.generated_dirs`. Everything else — including a helper that feels
"too small for a class" — is a method: public if another ring calls it, private (`_leading_underscore`)
otherwise. A rule class with no collaborators still takes its tunables through `__init__` (see
`GreetingRenderer` in `app/use_cases/greetings/policies/` in the template) rather than as bare module constants, so a caller can vary them.

## CA-19 in Python form

`mypy tests/support/` inside the unit suite (`test_ca_19_...` in `test_architecture.py`), filtered
to `[call-arg]`/`[attr-defined]` lines under `tests/support/` — the two error codes that mean "a
constructor's arity or an attribute drifted", not a general type-check gate (the rest of `app/`
may carry unrelated, out-of-scope mypy findings).

## CA-26 in Python form

Pure: runs under doctest.

```python
def humanize(name: str) -> str:
    """underscores -> spaces, Title Case, domain acronyms uppercased ('revenue_vnd' -> 'Revenue VND').

    Example:
        >>> humanize("revenue_vnd")
        'Revenue VND'
    """
```

Impure (I/O, an awaited coroutine, needs Settings/a pool/a client): `# doctest: +SKIP` on every `>>>`
line, still a truthful call and a truthful sample return. A long call wraps with `...` lines; the
directive may sit on the first line.

```python
    def parse(self, tool_name: str, arguments: dict[str, Any], *, language: Language, game_id: str,
              catalog: CatalogSnapshot) -> ParsedEnvelope:
        """<existing prose, unchanged>

        Example:
            >>> parser.parse(  # doctest: +SKIP
            ...     "emit_plan", {"answer": "..."}, language="en", game_id="ptg", catalog=catalog
            ... )
            ParsedEnvelope(envelope=PlanEnvelope(status='plan', language='en', ...), errors=())
        """
```

- Receiver named for its class in snake_case (`parser.parse(...)`); a `@property` as `>>> handler.router`
  + output; async as `>>> await store.get_turn(...)`; `-> None` has no output line. Realistic values,
  never `x`/`foo`; elide long reprs with `...`.
- A docstring that is only the block opens with `"""` on its own line, then `Example:`, then the
  indented `>>>` lines (the template's form; `ruff format` keeps it). With the header on the quote line
  (`"""Example:`), `ruff format` dedents the block to the header's level; doctest and CA-26 still pass.
- Companion run, with `doctest_optionflags = "ELLIPSIS NORMALIZE_WHITESPACE"` under
  `[tool.pytest.ini_options]`:

  ```sh
  uv run pytest --doctest-modules app -o addopts="" --ignore=<generated dir>
  ```

  The template's arch test runs the same doctests in-process (`test_ca_26_examples_run` in
  `test_architecture.py`), so the normal gate covers them.
