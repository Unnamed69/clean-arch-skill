# Clean Architecture rulebook

Single source of truth. Every other file in this skill cites rules by id (`CA-05 constructor-injection`).
Idiom mapping (how "port interface", "named immutable record", "Null Object" are spelled in a
language) lives in `lang/<lang>.md`; the concrete check for each Tripwire lives there too.

Provenance: `R1…R10` are the rules of the chat-v2 refactor (plan `260920-1535-class-based-di-refactor`
§0 + commit `457b3ecd`); `P1` is its predecessor plan (`260918-1103-clean-architecture-refactor`,
the vibe-coded smell list); `L` is a `docs/lessons-learned.md` entry. R5–R10 were each found by a
review AFTER the refactor was declared done — this rulebook exists so they land on day one. `D`
marks the chat-v2 `domain/rules` dissolution (commit `5b52b9a1`): CA-20, CA-21, the CA-17 tripwire
correction and the move-aware hygiene bullets come from it. `R12` marks the chat-v2
infrastructure-root cleanup (commit `d696e3c3`): CA-22 and the CA-17 relocation of triggers to
`interfaces/` come from it. `R13` marks the chat-v2 placement manifest + agent stop-gate (commit
`644beac3`): CA-23, the agent stop-gate (`references/enforcement-and-hooks.md`), the agent rules
file (`references/project-docs.md`) and the design-first packet list come from it. `R14` marks the
chat-v2 interactor/policy split (commit `75bbc090`): the `use_cases/<feature>/policies/` home and
CA-23's closed interactor-verb / policy-role-noun allow-lists come from it. `R15` marks the
chat-v2 write-behind split (commit `28e44cd7`, generic buffer vs retrieval adapter): CA-22's `mechanism_dirs`,
their import tripwire and CA-07's sibling-repository check (its "write-behind adapters never bind to a
concrete store" contract, generalised) come from it. A bare commit hash cites a chat-v2 commit with no
plan behind it: `8d86ef2b` (with its lesson) gives CA-24, `b9ca0526` gives CA-25. `U` marks a user
request with no incident behind it: CA-26 (chat-v2, 2026-10-08), CA-30 and CA-31 (ticket-sync,
2026-12-25). `G` marks the gusi_nodejs_api
clean-architecture refactor: its learner tracking (commit `12335ad9`, two Mongo collections in one
transaction per write set behind a port) gives CA-27 and the CA-02 type-only tightening; its checkout
fulfilment (two store writes and a mail, each failure logged and the next step run anyway) gives CA-28
and the `utils/saga` runner; its operator CLI (PR #1273, steps X.1–X.5, fixed by `dbae62ac` and
`29d9752f`) gives CA-29 and `references/multiple-apps.md`. `U` also marks the ticket-sync scope
decision (2026-12-14): §Scope.

## Layer map (rings)

Inner → outer. An arrow means "may import". Nothing imports outward.

```
utils            ring 0  stdlib only; generic pure helpers and generic control flow (bounded
                         retry, the saga runner — CA-28), one category per file
  ↑
domain           ring 1  entities and value objects with the guards that keep them valid, domain
  │                      errors, id spellings — what stays true without this service (CA-20).
  ↑                      stdlib + utils (+ one validation lib if decided)
use_cases        ring 2  <feature>/ interactors; <feature>/policies/ the pure pipeline policies
  ↑                      they compose; ports/ (interfaces + the records crossing them); dto/ (what handlers get
  │                      back); config (immutable value records); errors; cross-cutting
  │                      interactors (health) at the root
  ├──────────────┐
interfaces       infrastructure            ring 3, SIBLINGS: neither imports the other
 (handlers,       ├ providers/     open a service, own lifecycle, sole readers of settings + SDKs
  guards,         ├ repositories/  implement ports over providers; build port records
  mappers,        ├ <generated>/   generated query code (sibling of providers)
  <trigger>/      └ <mechanism>/   declared, stdlib-only machinery repositories compose (CA-22)
   timers / queue consumers calling inward)
                  (+ the settings module; nothing else — CA-22)
  ↑              ↑
bootstrap        ring 4  composition root: wire() + Container(start/aclose) + Server;
                         one builder + container per app (CA-29)
  ↑
main             entry point, one per app: build that app's settings once, wire, run
```

Directory names are the contract: every check discovers code by ring directory
(`references/enforcement-and-hooks.md` §Convention over registration).

## Scope: the core source only

The rings, and every rule below, govern the **source root** and nothing else: Python `app/`,
TypeScript `src/`, Go `internal/`. That is where the service's business rules live, and keeping
those rules independent of frameworks and I/O is what the layers are for.

Code outside the source root that needs none of those rules is an **outsider**: a schema migrator
(`cmd/migrate`), a code generator (`tools/`), a one-off or operational script (`scripts/`),
migration files, build and CI files. An outsider calls the libraries it needs directly and stays
as simple as its job. It gets no port, interactor, provider, repository, composition root or
placement row, and nothing is added to the source root on its behalf.

- **The test:** does this code need a use case or a domain rule the core owns?
  - No: it is an outsider. Write the direct version (`cmd/migrate/main.go` calls the migration
    library itself).
  - Yes: it is an app of the service behind another transport (an operator CLI that runs admin
    use cases, a queue worker, a cron job). Its work goes in the rings, its entry point stays
    thin, and CA-29 with `references/multiple-apps.md` applies.
- **Location is the usual signal, not the test.** The entry point of an app (`cmd/api/main.go`,
  `src/main.ts`) also sits outside the rings, and it still only loads settings, wires and runs.
- **An outsider that grows business rules has become an app.** When a script starts repeating a
  validation, a mapping or an invariant the core also holds, move that rule into the core and let
  the tool call it; never keep two copies.
- **Imports go one way.** An outsider may import from the source root (settings, utils, a domain
  type). The source root never imports an outsider.
- **Why:** U, ticket-sync 2026-12-14. A migrate app whose whole work is one `goose` call was
  designed as command → interactor → port → repository → two providers: eight files, five
  placement rows, four pass-through types, and the driving-adapter ring registered for it. The
  user: "the clean arch only happens in the core source … the outsiders, for example
  `cmd/migration/…`, should access directly … keep things simple and avoid complication when
  unnecessary." The built version is one `main.go` that calls the library.
- **Smell:** an interactor, port or repository whose every method is one call to the next layer,
  written for a tool; a placement row or a ring registered for a tool; "CLI commands live in
  `interfaces/cli/`" applied to a tool that runs no use case; a provider written so that a script
  does not import a library.
- **What still holds outside:** the project's own hygiene rules where it declares them for those
  directories (secrets never printed, one place reads the environment, each binary links only what
  it uses), and CA-24 for build files. They are not ring rules.
- **Docs:** `ARCHITECTURE.md` lists each kind of outsider in a short "Outside the source root"
  table (path, what it holds); the placement manifest (CA-23) does not.

## Severity (audit ranking)

| Class | Meaning | Rules |
|---|---|---|
| S1 structural | wrong dependency direction or hidden wiring; spreads with every copy | CA-01 CA-02 CA-07 CA-09 CA-15 CA-16 CA-21 CA-22 CA-29 |
| S2 silent-corruption | turns a mis-wire into a wrong value instead of a crash, or a failure into half-written state | CA-10 CA-11 CA-12 CA-13 CA-14 CA-27 CA-28 |
| S3 shape | makes code untestable or unreviewable, no wrong value yet | CA-03 CA-04 CA-05 CA-06 CA-08 CA-17 CA-20 CA-23 |
| S4 recommended | adopt when the project has the trigger (SQL, test-support helpers, a git work tree); code-shape hygiene | CA-18 CA-19 CA-24 CA-25 CA-26 CA-30 CA-31 |

## Provenance table

| Id | Name | From | Tripwire kind |
|---|---|---|---|
| CA-01 | dependency-rule | P1 | import-contract |
| CA-02 | framework-free-core | P1 | import-contract |
| CA-03 | utils-at-the-bottom | R3 §1 ring 0 | import-contract |
| CA-04 | ports-owned-inward | P1 ("no ports") | import-contract + review |
| CA-05 | constructor-injection | **R1** | AST + review |
| CA-06 | no-free-functions | **R3** | AST |
| CA-07 | providers-and-repositories | **R2**, R15 | import-contract |
| CA-08 | config-as-values | P1 ("settings read everywhere") | import-contract |
| CA-09 | no-service-locator | P1, plan-2 §5 | grep/AST |
| CA-10 | fail-loud-boot | P1, L (import guards) | grep/AST |
| CA-11 | named-port-shapes | **R4** | AST |
| CA-12 | read-ports-directly | **R5** | AST |
| CA-13 | null-object-not-null | **R6** | AST |
| CA-14 | probe-through-ports | **R7** | AST |
| CA-15 | composition-root-wires | **R8** | AST |
| CA-16 | handlers-take-interactors | **R9** | import-contract |
| CA-17 | triggers-outside-use-cases | **R10**, R12 | AST |
| CA-18 | queries-outside-code (recommended) | plan-2 §4.3 | grep/AST |
| CA-19 | support-helpers-typechecked (recommended) | L (P3 drift) | type-check |
| CA-20 | domain-holds-enterprise-knowledge | **D** | review (CA-02 catches its loudest symptom) |
| CA-21 | adapters-take-data-not-policy | **D** | import-contract |
| CA-22 | infrastructure-holds-only-adapters | **R12, R15** | directory scan |
| CA-23 | placement-manifest | **R13** | directory + AST scan (N/A until adopted) |
| CA-24 | sources-are-tracked (recommended) | L `8d86ef2b` | `git check-ignore` (N/A outside a git work tree) |
| CA-25 | named-predicates-over-negated-compounds (recommended) | `b9ca0526` | AST (the De Morgan flip: review) |
| CA-26 | function-examples (recommended) | U (chat-v2 2026-10-08) | AST + doctest (py); review (ts, go) |
| CA-27 | atomic-write-sets | **G** `12335ad9` | review (CA-02 catches a driver session type in a port) |
| CA-28 | sagas-span-stores | **G** | review (the runner rejects a misordered saga before any step runs) |
| CA-29 | one-composition-root-per-app | **G** PR #1273 | behaviour tests (real process outside the repo) + review |
| CA-30 | no-flag-arguments (recommended) | U (ticket-sync 2026-12-25) | AST |
| CA-31 | no-scaffolding-tests (recommended) | U (ticket-sync 2026-12-25) | review (after the implementation, never during it) |

---

## CA-01 dependency-rule

- **Rule:** source dependencies point inward along the layer map; `interfaces` and `infrastructure` are siblings that never import each other.
- **Why:** chat-v2's indexer use case imported the concrete gateway, LLM and OpenSearch clients and *constructed* the LLM client inline; routers imported `asyncpg` to map errors and ran SQL in the health route.
- **Smell:** an import of an outer ring from an inner one; a use case naming a concrete adapter class; a handler importing a DB driver.
- **Fix:** declare a port in `use_cases/ports/` from the call site's needs (CA-04), implement it in `infrastructure/repositories/`, inject it (CA-05).
- **Tripwire:** import-contract — a layers contract over the ring directories, run inside the unit suite (no cache).
- **Scope:** all hand-written source. Type-only imports may be excluded if the tool supports it (they carry no runtime edge).

## CA-02 framework-free-core

- **Rule:** `domain` and `use_cases` import only stdlib, `utils`, in-project inner rings, the everywhere-allowed libraries (`references/enforcement-and-hooks.md` §Everywhere-allowed libraries; Python default `pydantic`), and an explicit short per-ring allow-list.
- **Why:** P1 decision 1: web framework, DB drivers, HTTP clients, YAML, ML libs and settings loaders never enter the core; that is what makes interactors testable with fakes. D: chat-v2 guarded the core with a DENY-list, so `lingua` (an NLP model) entered `domain/rules/language_detector.py` with every gate green — a deny-list only knows the libraries someone already thought of. G: the TS and Python kits skipped type-only imports here, so a port could take `import type { ClientSession } from 'mongoose'` (a transaction handle, CA-27) with every gate green.
- **Smell:** a web-framework exception raised from a use case; a driver type in a port signature.
- **Fix:** translate at the adapter: the repository catches driver errors and raises a port error from `use_cases/errors`; the handler maps port errors to transport codes.
- **Tripwire:** import-contract, expressed as an ALLOW-list (stdlib + project + listed libs), not a growing deny-list. New lib = a registration point. Type-only imports count (TS `import type`/`export type … from`, Python `if TYPE_CHECKING:`; Go has none): a driver type in a signature couples the core with no runtime edge.
- **Scope:** `domain/`, `use_cases/` (`utils/` is stricter — stdlib only — under CA-03).

## CA-03 utils-at-the-bottom

- **Rule:** `utils` is ring 0: stdlib plus the everywhere-allowed libraries only, imports no project ring, one category per file (`text`, `collections`, `timing`, `redaction`, `saga`…). Generic control flow that only calls the functions it is handed (bounded retry, the saga runner of CA-28) belongs here too: it is reachable from every ring and holds no I/O of its own.
- **Why:** chat-v2 had four private copies of the same dedupe helper and two `_ms` timers; moving them to ring 0 let every ring share one copy without creating an upward edge.
- **Smell:** duplicated private helpers across rings; a `utils` file importing a domain type; a `helpers.py` grab-bag; a stateless text/number helper living as a method on a service class that other classes take as a collaborator only to call that helper (chat-v2 `LanguageDetector.normalize`/`tokenize`: four classes injected an NLP detector just to fold strings, and an entity took it as a parameter behind a type-only import to dodge a cycle).
- **Fix:** move the pure generic helper to `utils/<category>`; anything that needs a domain type is a method on that type instead.
- **Tripwire:** import-contract — `utils` forbidden from importing every project ring and every third-party lib.
- **Scope:** `utils/`.

## CA-04 ports-owned-inward

- **Rule:** a use case reaches the outside world only through a port interface declared in `use_cases/ports/`; the port module owns every record that crosses it; use cases return DTOs (not domain entities) to handlers.
- **Why:** P1: orchestrators took `pool, embedder, settings, os_client` as untyped positionals; the only interface was `Embedder`; tests faked the DB driver by pattern-matching SQL fragments. Later a domain entity leaked into a wire DTO and had to be mirrored as `IndexRunDto`.
- **Smell:** untyped collaborator params; fakes that parse SQL; an entity returned straight to the transport.
- **Fix:** derive each port's methods from today's call sites (not from the backend's API); put the records beside the port; map entity→DTO in the interactor. A concept two ports share, and a domain rule also consumes, is a domain entity (chat-v2 `ScoredHit`). The code that PARSES a shape lives with whoever DEFINES it: if the interactor passes the response schema to a generic `complete_json(schema=…)` port, the reader of that schema stays beside the schema in the use-case ring — moving it into the adapter splits one contract across two rings and makes a generic adapter know one feature's shape.
- **Tripwire:** import-contract covers "use cases never import infrastructure" (via CA-01); port-as-parameter-type and DTO mapping are review-only (no cheap mechanical proof).
- **Scope:** `use_cases/`.

## CA-05 constructor-injection

- **Rule:** every component is a class (Go: a struct with a `New` or `NewX` constructor) that receives every collaborator through its constructor and never constructs a collaborator itself.
- **Why:** R1. Monkeypatch seams (`build_objects=…`, `fuse=…`, module-level factory names patched by tests) were how chat-v2 tested; constructor kwargs replaced all of them.
- **Smell:** `SomeService()` inside a constructor or method; a module-level factory a test must patch; a class with no constructor that still has collaborators.
- **Fix:** add the collaborator as a constructor parameter; the composition root builds it. Rule classes with no collaborators take tunables as constructor args with defaults. I/O providers: constructor stores config + injected client factory; `open()`/`aclose()` do the async work (no await in a constructor). Tolerated: a PRIVATE per-call state object built inside a method (chat-v2 `_BuildRun`, `_CallBudget`) — list it as a tolerated exception.
- **Tripwire:** AST — every class either declares a constructor or is declarative (record, interface, exception, settings model). "Constructs no collaborator" is review-only (a soft heuristic may warn).
- **Scope:** all hand-written source; generated code exempt. **Value vs collaborator:** a value (a compiled snapshot, a config number, a request) may be passed per call and is not injected; a collaborator (something you delegate to) is.

## CA-06 no-free-functions

- **Rule:** no free (module/package-level) function does I/O or holds state. Free functions are only: pure helpers in `utils/`, constructors (`NewX`), and the single entry point. Everything else is a method; internal-only helpers are private methods; constants live on the class that owns the concept.
- **Why:** R3. chat-v2's `dependencies.py` was a set of module functions smuggling wiring past DI; a module-level `app = create_app()` forced a service locator.
- **Smell:** module-level `def` outside `utils`; a package-level function taking a DB handle; module globals holding clients.
- **Fix:** fold into the owning class as a method (public if tested/used outside, private otherwise); generic pure logic → `utils/<category>`.
- **Tripwire:** AST — top-level function definitions outside `utils/`, generated dirs, and the entry point fail. Go: package-level `func` outside `utils` that is not `New`/`NewX`/`main` fails; package-level `var` holding a non-constant fails.
- **Go:** a constructor is `New` or `NewX` (Go convention: `pkg.New` when the package has one primary type, as in `log.New`); `Newfoo`, `Newer`, `New_` are free functions. A pure value-constructor file (a logger's typed fields `log.String`, `log.Err`) takes one RP-3 exception scoped to that single file, with reason and owner — never a widened rule.
- **Scope:** all hand-written source.

## CA-07 providers-and-repositories

- **Rule:** infrastructure splits in two. **Providers** open a service (pool, search cluster, HTTP client, model, file tree), own its lifecycle (`open`/`aclose`), and are the only code that reads settings or imports an SDK/driver. **Repositories** implement ports over providers and build port records; they import no settings and no driver. A repository never imports a sibling repository: a file under `repositories/<a>/` imports nothing under `repositories/<b>/` (b ≠ a).
- **Why:** R2. Before the split, adapters read ~45 settings fields and drove clients directly. During the split, error classes placed in provider modules dragged `httpx`+`Settings` into repositories through a TRANSITIVE import (lesson D13); the tempting "allow indirect imports" flip would have deleted the rule. R15: chat-v2's write-behind retrieval adapter needed the Postgres store's write, and its contract "write-behind adapters never bind to a concrete store" kept it on a consumer-owned `RetrievalLogStore` Protocol instead of an import; generalised here to every pair of repository dirs.
- **Smell:** a repository importing an HTTP/DB library; a repository reading settings; an adapter that both opens a pool and parses rows; a repository importing another tech's repository to reuse its write.
- **Fix:** split the class along transport vs parse. Types both halves need at runtime (errors, driver-free DTOs) live in a driver-free sibling module (`providers/<tech>/<tech>_error`), re-exported by the provider. Type-only imports behind the language's type-only import form. A repository needing a sibling's capability → a narrow Protocol owned by the consumer, satisfied structurally by the sibling repository, wired in the composition root.
- **Tripwire:** import-contract — layers `repositories → providers | generated`; `repositories` and `interfaces` allowed only stdlib + project + an allow-list (transitive). A file under `repositories/<a>/` importing `repositories/<b>/` (b ≠ a) fails: what "repository `<a>` imports sibling repository `<b>`", fix "consumer-owned narrow Protocol satisfied structurally, wired in bootstrap". Type-only imports count. Files directly in `repositories/` belong to no store (shared): never flagged in either direction (root → `<b>`, `<a>` → root, root → root).
- **Scope:** `infrastructure/`.

## CA-08 config-as-values

- **Rule:** settings are loaded once by the entry point, read only by providers and the composition root, and reach inner rings as immutable config records (`RetrievalConfig`, `SweepConfig`…) declared in `use_cases/config`.
- **Why:** P1: ~45 direct settings reads outside the composition root, plus a scheduler reading `os.environ` at tick time; a cached global `get_settings()` existed only because routers re-read it.
- **Smell:** settings object imported in a use case; env reads outside providers; a cached settings singleton.
- **Fix:** `Settings` gains one method per config record; the composition root passes records; a runtime-togglable flag becomes an injected callable/port.
- **Tripwire:** import-contract — the settings module is forbidden for every ring except providers, bootstrap, main.
- **Scope:** all rings.

## CA-09 no-service-locator

- **Rule:** components get dependencies from their constructor only; nothing fetches them from a framework state bag, global container, or registry at call time.
- **Why:** P1: seven objects stuffed onto `app.state`, routers fetching with `getattr(state, …, None)`. Plan-1 kept it as `dependencies.py` + `TYPE_CHECKING` import trick; plan-2 had to delete it — a whole detour.
- **Smell:** `app.state`, `request.app.…`, `container.get(…)`, `ctx.Value(key)` for services, DI-framework resolve calls outside the composition root; a module-level setter the composition root calls so legacy code can reach a ring object (`setUserCourseEnrolment(enrolment)`) — a locator with one writer, tolerated only while a refactor lasts (`references/refactor-playbook.md`, "Legacy seams").
- **Fix:** handlers are classes built by the composition root with their interactors; the server mounts `handler.router()`.
- **Tripwire:** grep/AST — the language's state-bag spellings anywhere in source, zero allow-list.
- **Scope:** all hand-written source.

## CA-10 fail-loud-boot

- **Rule:** a missing module, missing required config, or unreachable required backend is a boot failure. No import-error guards, no stub fallbacks, no degraded mode unless the product explicitly specifies one.
- **Why:** P1/L: four staged-delivery `try/except ImportError` guards plus a duplicate stub client meant a rename would boot a service answering `/healthz` 200 with indexing, gloss expansion and the real client all off.
- **Smell:** `except ImportError`; `try { require(...) } catch`; a `log.warning("disabled until …")` return-None path; a fallback client.
- **Fix:** delete the guard in the same change that lands the module; validate required config before constructing anything (CA-15).
- **Tripwire:** grep/AST — import-guard spellings under source (Go: compile already fails; check for build-tag stubs instead, see `lang/go.md`).
- **Scope:** all hand-written source.

## CA-11 named-port-shapes

- **Rule:** a port method takes and returns bare scalars or named immutable records — never an anonymous tuple/positional pair — on the way in and the way out.
- **Why:** R4. `Embedder.embed_docs(list[tuple[str,str]])`: swapping `(title, search_text)` embeds every title as its body with no error, only worse retrieval. The rule first covered 3 Postgres ports via a file allow-list; widened later to every port by scanning the directory.
- **Smell:** tuple/array-tuple types in port signatures; `counts, versions = port.x()`; generated `*Row` types leaking through a port.
- **Fix:** a record named after its meaning (no `Row` suffix) in the port module; repository maps once (`_to_<model>`).
- **Tripwire:** AST — every interface method under `use_cases/ports/` (sync and async, keyword-only params included); tuple types fail. Scans the directory, not a list.
- **Scope:** ports only. Domain-internal shapes between two rule classes, and an adapter speaking its SDK's required shape, are out of scope.

## CA-12 read-ports-directly

- **Rule:** a ring that owns a contract reads it directly; if an attribute is worth reading, it is declared on the port.
- **Why:** R5. `getattr(embedder, "model_name", "unknown")` in seven places: `"unknown"` was written to the run log, served on health, and compared to decide vector reuse — silent re-embed or silent wrong reuse instead of a crash.
- **Smell:** reflective read with a literal name and a default (`getattr(x,"a",d)`, `x?.a ?? d` on a port-typed value, `reflect`/type-assert-with-fallback on an interface you own).
- **Fix:** declare the member on the port, read it directly, assert every implementation conforms (a conformance test per port).
- **Tripwire:** AST — literal-name reflective read with default in `domain/`, `use_cases/`, `bootstrap/`. A computed name stays legal.
- **Scope/exemptions:** `infrastructure/` exempt — adapters face third-party surfaces they do not own; hedging there is correct.

## CA-13 null-object-not-null

- **Rule:** a collaborator is never nullable. A switchable feature ships a Null Object implementing the port (returning the EMPTY value), and the one branch that reads the switch lives in the composition root.
- **Why:** R6. `ReindexGame(expand: ExpandDocuments | None)` leaked a deployment flag two rings in, and the caller answered what OFF means — the literal `"off"` fed into the corpus identity hash. Same shape had spread to three more constructors and four nullable container fields before anyone named it.
- **Smell:** nullable constructor param typed as a port/class; `if self._x is not None:` around a collaborator call; a container field that is `None` when a flag is off.
- **Fix:** `NoX` next to the port (zero-field immutable record), required param, flag read once in the composition root. An empty value type (`AliasMap()`) is its own Null Object.
- **Tripwire:** AST — nullable-annotated constructor params in `domain/`, `use_cases/`, `interfaces/`, `bootstrap/`; structural match (not substring: `Callable[[], None]` is fine). Zero allow-list.
- **Scope/exemptions:** constructors only — a nullable VALUE param on a regular method is legal. `infrastructure/` exempt: `client: SDKClient | None = None` is an adapter's test seam.

## CA-14 probe-through-ports

- **Rule:** the composition root drives provider LIFECYCLE (`open`/`aclose`) and asks every question about what a backend contains or answers through the port the use cases use.
- **Why:** R7. A boot probe `await opensearch.cluster_health()` accepted any status while `SearchIndex.health()` called red unhealthy — a red cluster booted logging `opensearch ready: status=red` while `/healthz` said degraded.
- **Smell:** composition root calling a provider method that no port declares.
- **Fix:** construct the adapter before the probe (construction opens nothing) and call the port method.
- **Tripwire:** AST, name-based — {public provider methods} − {names any port declares, incl. interface data members} − {lifecycle pair}; any call to a survivor in `bootstrap/` fails. The test asserts the original offender is still in the derived set, so a rename cannot hollow it out.
- **Scope:** `bootstrap/`.

## CA-15 composition-root-wires

- **Rule:** the composition root WIRES; it never WORKS. `wire()` is synchronous, constructs the whole graph, opens nothing, fetches nothing. Phase two is `Container.start()`: probe once through the port (CA-14) BEFORE opening, then open providers in boot order. `Container.aclose()` closes in reverse. The entry point is `wire()` → `try start() … finally aclose()`, so teardown exists before anything is open. Remote state is never compiled into the graph — it goes behind a port that can be asked again (TTL). A feature factory (`bootstrap/factories/<feature>-factory`, `<Feature>Factory`) is the builder split by feature — when two apps share wiring (CA-29) or when one builder outgrows a single read — and obeys the same rule: it constructs and returns, never awaits, never folds calls to two graph objects into a closure. Factories live under `bootstrap/factories/`, never at the bootstrap root, so the root lists only the composition root itself (the builder contract, builders, containers, server, entry adapters).
- **Why:** R8. `ContainerBuilder.build()` was async and did four network round trips while constructing: no test could build the graph; `providers` was a local list, so a failing probe left an open pool with no `Container` in existence to close it; the glossary was compiled once and frozen for process lifetime (one bad second at boot → zero aliases forever, silently). Plan-2 itself had specified that async `build()` — the plan encoded the bug. G (PR #1190): forty feature factories sat beside the builders at the bootstrap root, so the composition root could not be read as a list; one of them passed `sealAsServed: async s => sealed.markSealedAsIs(await derive.execute(forms, s))` — an interactor written as a closure inside wiring, which the wiring-module-only `await` scan never saw.
- **Smell:** `async`/`await`/blocking I/O in the wiring module or a factory; a provider opened before the object that closes it exists; a remote document parsed into a long-lived field during boot; a `*Factory` beside the builders at the bootstrap root; a factory closure that awaits or calls two graph objects (`async s => a.x(await b.y(s))`) — an interactor in disguise; a factory importing a builder or a container.
- **Fix:** split `build()` into `wire()` + `Container.start()`; every provider implements the lifecycle pair (no-op `open()` if its client is lazy); remote snapshot → `XSource.current()` port + interactor with TTL, single-flight, never-blank-on-empty-refresh. Factories: move them to `bootstrap/factories/` in a rename-only commit (imports follow) and point the factory placement row there; a closure that works becomes an interactor (orchestration) or a class the factory constructs (a sleep becomes a `Sleeper` in `utils/`).
- **Tripwire:** AST — no await/async (Go: no network/`Open`/`Ping` call, no goroutine; see lang file) in the wiring module or any file under `factories_dir` (default `bootstrap/factories`); no remote-compile call under `bootstrap/`. Placement (CA-23): the row `bootstrap/factories/*-factory` (`*Factory`) lands with the first factory; the bootstrap root row never admits `*Factory`, so a factory left at the root fails it. Behaviour tests: wire with no live dependency; a failed start closes every provider it opened.
- **Scope:** wiring module and `factories_dir` (await ban); all of `bootstrap/` (remote-compile ban). `start()`/`serve()` await by design — wiring is construction, starting is lifecycle.

## CA-16 handlers-take-interactors

- **Rule:** a handler/controller depends on interactors (use cases), never on a port. Handing work to a trigger (a timer or queue consumer in `interfaces/<trigger>/`, CA-17) is allowed.
- **Why:** R9. `InternalHandler(scheduler, search_index, guard)` probed the port inline: transport knew the port shape, any admin action could mutate the index bypassing the application layer, and its test double was a whole five-method port. The layers contract could not see it — ports live inside `use_cases`, which interfaces may import.
- **Smell:** a port type in a handler constructor; policy (`try/except` + health branch) in a handler method whose only job is a status code.
- **Fix:** add the missing interactor (`CheckIndexReadiness.execute() -> bool`); the handler maps its answer to a status.
- **Tripwire:** import-contract — `interfaces` forbidden from importing `use_cases/ports` DIRECTLY (indirect via an interactor allowed — that is the design).
- **Scope:** `interfaces/`. Composition root exempt by definition.

## CA-17 triggers-outside-use-cases

- **Rule:** a use case is invoked; it never decides when it runs. Timers, schedulers, polling loops and queue consumers are TRIGGERS: driving adapters in `interfaces/<trigger>/` (e.g. `interfaces/scheduling/`) that call the interactor inward, like a handler.
- **Why:** R10. `IndexScheduler._loop` (`while True` + sleep) lived in `use_cases/`; the file was already named `index_sweep_coordinator` while the class was `IndexScheduler` — the mismatch was the finding. Fix was a SPLIT (timer out, guard/policy in), not a move: a wholesale move breaks CA-01 because a handler calls the policy half. R12: the split-out timer first landed as `PeriodicSweepDriver` at the `infrastructure/` root, beside providers and repositories. That is the wrong side: a timer that invokes a use case is an entry point (driving adapter), the same kind of thing as an HTTP handler; providers and repositories are driven adapters. It moved to `interfaces/scheduling/index_sweep_timer.py` as `IndexSweepTimer`. The `*Driver` name was wrong too — "driver" already means a DB/SDK client.
- **Smell:** unbounded loop, `sleep(interval)`, ticker, cron parsing, or task cancellation in `use_cases/`; a class whose name says "scheduler" while its file says "coordinator".
- **Fix:** a `<Thing>Timer` (or `<Thing>Consumer`) in `interfaces/scheduling/` (or `interfaces/<trigger>/`) owns start/stop/loop/interval and calls `tick()`; it is started/stopped by the server lifespan, not `Container.start()`; interval config moves to the timer; the interactor keeps the one-at-a-time guard and results. Avoid `*Scheduler` (the name that hid the policy/timer mix), `*Driver` (means a DB/SDK client) and names colliding with interactor methods (`trigger()`).
- **Tripwire:** AST — an infinite-loop form (`while True`, `for {}`, `while (true)`/`for (;;)`) under `use_cases/` whose body WAITS ON THE CLOCK OR THE WORLD (awaits, sleeps, reads a ticker/timer, blocks on a channel/select), plus `setInterval` anywhere there. A `break` or `return` does NOT exempt a loop: a daemon that breaks on a stop flag is still a daemon. A synchronous infinite-form loop with no wait (a greedy match/scan loop) is a parse loop and stays legal, as does bounded retry backoff (`for attempt in range(n)` + sleep) inside one operation. D: the first version exempted any loop with its own `break`, which a packet agent then generalised; it let exactly the shape this rule exists for through.
- **Scope:** `use_cases/`.

## CA-18 queries-outside-code (recommended)

- **Rule:** when the project talks SQL, every statement is a named query in a `.sql` file compiled to typed code by a generator (sqlc or equivalent); hand-written source holds no SQL text. The driver codec and the generated converter never both (de)serialise a value.
- **Why:** plan-2 §4.3: SQL string constants and fakes that pattern-matched SQL fragments; later the driver jsonb codec + generator converter double-encoded (lesson).
- **Smell:** SQL keywords in string literals; test fakes matching SQL substrings.
- **Fix:** queries dir + generator config; repositories call generated methods; the generated dir is registered as generated (exempt from hand-written checks); a "generated code is current" diff check in the suite.
- **Tripwire:** grep/AST — SQL keywords in string literals outside the generated dir, in a package that can run SQL: a directory in which some file imports a library that runs SQL text (each kit's list, replaced in config) or the generated code. The whole package is judged, because a file runs a statement through a handle built next door without importing the driver. A package with no database access may hold a literal that only looks like SQL (an outside system's `update:status`). Not seen: a statement kept in a package that imports neither and handed to another package's method that takes SQL text; such a method is a review finding. Generator diff exits 0.
- **Scope:** adopt only if the project uses SQL. Tolerated: migration-runner bookkeeping, listed as exceptions.

## CA-19 support-helpers-typechecked (recommended)

- **Rule:** test-support helpers that only integration tests execute are type-checked inside the unit suite.
- **Why:** L: a constructor gained a required param; the integration-only container helper kept the old arity and stayed broken for three packets because nothing in the unit suite executed it.
- **Smell:** `tests/support/` builders only called under an integration marker.
- **Fix:** a unit test runs the type checker over the support dir and fails on call-arity / missing-attribute errors only.
- **Tripwire:** type-check (Go/TS: the compiler already covers this when support code is in the build; see lang file).
- **Scope:** test support code.

## CA-20 domain-holds-enterprise-knowledge

- **Rule:** `domain` holds what would stay true if this service did not exist: entities, value objects, id spellings, the shared vocabularies every ring speaks (lane names, status enums) — and the rules that keep that data valid. Clean Architecture's entity is critical business data together with the critical business rules that operate on it ("an object with methods, or a set of data structures and functions"): a rule true of the data wherever it is used (a question with no correct answer cannot be passed; a retired version takes no new enrolments) sits beside the data, not in a use case. A question about the data is a predicate (`isRetired()`); a rule that must never be broken is a guard that throws a domain error (`domain/errors/`, no transport status — an outer ring maps it). Pipeline policy — ranking, fusion weights, query expansion, document rendering, prompt building, validation of an LLM's output, anything tuned for this product's behaviour — is application logic and lives in `use_cases/<feature>/policies/`, under the feature whose interactor composes it. DTOs are not domain either: they are the use-case boundary (`use_cases/dto/`).
- **Why:** D. chat-v2's layer map said "domain = entities + rules (pure)", so every pure class went into `domain/rules/`: 13 classes, of which 11 were one feature's pipeline (RRF with weights 2.5/2/2/1 and k=60, result diversification, search-text rendering, a 983-line corpus builder). "Pure" was the wrong test. The misplacement hid three further defects: an NLP library in the core (CA-02), infrastructure importing a policy class for its constants (CA-21), and a shared vocabulary (lane names) owned by an algorithm class that infrastructure reached into. G is the inverse: the TypeScript kit spelled records as interfaces and banned free functions, so entity behaviour had nowhere to go. 114 entity modules held only types and every invariant became a use-case policy: `AnswerKeyRules` under one feature's `policies/` was imported by five features, and a retirement guard threw an HTTP-flavoured use-case error on four features' paths. Each caller had to remember to ask.
- **Smell:** a domain class whose only consumer is one interactor or one feature; tuned constants (weights, thresholds, caps, `k`); a class that renders, parses or prompts; a third-party import in domain; infrastructure or DTOs referencing constants that sit on an algorithm class (`RrfFuser.NAME_LANE`). The inverse: a domain of types only while a `use_cases/<feature>/policies/` class is imported by several features, takes only domain types and is shaped as a predicate, guard or default (`is*`/`has*`/`assert*`/`<x>Of`); a use-case error thrown by a rule about one entity's data.
- **Fix:** ask of each domain class "would this still be true if the service were rewritten tomorrow?" If no, move it to `use_cases/<feature>/policies/` under the feature whose interactor composes it, named for its role noun (pure move, tests follow; CA-23). A shared vocabulary moves to a domain entity module (`entities/lane.py`: a `Literal`/enum + an order tuple) and the algorithm imports it. Stateless helpers go to `utils/` (CA-03). A third-party capability goes behind a port with an infrastructure adapter (CA-01/CA-02). Do NOT answer the misplacement by making domain DTO-only: an anemic domain is its own smell — entities keep the behaviour that enforces their own invariants. The inverse fix: move the rule into the entity's module as behaviour (`lang/<lang>.md` §Idiom mapping, "Entity behaviour": a method on the record in Python and Go; in TypeScript a value-object or rule class beside the `interface`, since records stay interfaces and CA-06 bans free functions). A guard throws a `DomainError` subclass from `domain/errors/`; the interactor or handler maps it to the transport (the 409 stays outer). Callers drop their own copies of the check.
- **Tripwire:** review — no cheap mechanical proof of "enterprise vs application". CA-02's allow-list catches the loudest symptom (a library in domain) and CA-21 catches the adapter coupling. Audit, both directions: (1) every class under `domain/` with its consumers — a class consumed by one feature only is a finding to review; (2) every class under `use_cases/*/policies/` imported by three or more features whose inputs are domain types only — a candidate entity rule.
- **Scope:** `domain/`, and the shared policies under `use_cases/*/policies/` (audit 2).

## CA-21 adapters-take-data-not-policy

- **Rule:** providers and repositories import from `use_cases` only the contract: `ports/`, `dto/`, `errors`, `config`. They never import an interactor (`use_cases/<feature>/`) or a policy module (`use_cases/<feature>/policies/`). The interactor computes WHAT to ask (terms, filters, limits, ids) and passes it as data through the port; the adapter decides only HOW to ask its backend. No exception: triggers that call interactors live in `interfaces/` (CA-17), and nothing else lives in `infrastructure/` (CA-22).
- **Why:** D. chat-v2's OpenSearch lane-query builder was constructed with `QueryTermExtractor` (retrieval policy) and called it itself, and imported `RrfFuser` for lane-name constants. The layers contract allowed both (infrastructure sits above use cases), so "which terms does retrieval search for" was decided inside an adapter, invisible to the use case and its tests. Fix: a named `LaneTerms` record in the port module; `RetrieveObjects` computes it; the builder's constructor lost the collaborator.
- **Smell:** an adapter constructor taking a use-case class; an adapter import of `use_cases/<feature>/…` (interactor or `policies/`); an adapter reading constants off a policy class.
- **Fix:** add a named record for the computed inputs beside the port (CA-11), compute it in the interactor, pass it through the port method; move shared constants to a domain vocabulary module (CA-20).
- **Tripwire:** import-contract — `infrastructure/providers` and `infrastructure/repositories` may import `use_cases` only through `ports`, `dto`, `errors`, `config` (direct imports; the check scans the directory).
- **Scope:** all hand-written `infrastructure/` — by CA-22 that is `providers/` + `repositories/` + mechanism dirs (the settings module imports no use case; a mechanism importing one also fails CA-22).

## CA-22 infrastructure-holds-only-adapters

- **Rule:** every hand-written source file under `infrastructure/` lives in `providers/`, `repositories/`, the generated-code dir or a declared mechanism dir, or is the settings module (plus the package init). Nothing sits loose at the infrastructure root. A mechanism dir (config `mechanism_dirs`) holds tech-agnostic, stdlib-only machinery (a buffer, a batcher); it imports no first-party module outside `utils/` — no domain, use case, interface, bootstrap, provider, repository, generated code, settings or other mechanism dir — and no third-party library beyond the everywhere-allowed list. Mechanisms are composed by repositories only: a provider never imports one. Each `mechanism_dirs` entry sits strictly under `infrastructure/` and is disjoint from `providers/`, `repositories/`, the generated dirs and the settings module.
- **Why:** R12. Every import contract on infrastructure is scoped to `providers/` or `repositories/` (CA-07, CA-08, CA-21), so a module at the root sits outside all of them. chat-v2 had three hiding there: `EnvSyncFlag` (read Settings outside a provider), the sweep timer (a trigger, CA-17), and `RetrievalLogWriter`, whose docstring said it sat at the root BECAUSE providers may not import repositories — an escape hatch. R15: the writer's buffering became a generic `WriteBehindBuffer[T]` + `BatchSink[T]` Protocol under `infrastructure/write_behind/`, a declared mechanism dir that knows no store, entity or port; the retrieval adapter under `repositories/write_behind/` composes it with a consumer-owned `RetrievalLogStore` Protocol that the Postgres repository satisfies structurally (the repository keeps the trace→row mapping).
- **Smell:** a module at the infrastructure root; a docstring explaining why a file sits outside providers/repositories; a provider that "needs a repository"; a provider importing a mechanism.
- **Fix:** owns a lifecycle or wraps an SDK → `providers/`; implements a port over a provider → `repositories/`; triggers a use case → `interfaces/<trigger>/` (CA-17); an adapter needing another store's capability → a narrow Protocol owned by the consumer, satisfied structurally by the concrete repository, wired in the composition root — never an import of it; generated code → register the generated dir (RP-6); tech-agnostic machinery → a mechanism dir declared in `mechanism_dirs` (RP-8), composed by a repository that holds the store/entity/port knowledge. The mechanism's sink Protocol states its failure contract (e.g. `write_batch` all-or-nothing: raising = nothing stored), and every adapter sink honours it (one transaction) — the mechanism's `failed`/`written` counts are only honest if it does.
- **Tripwire:** directory scan — every hand-written source file under `infrastructure/` matches `providers/**`, `repositories/**`, a generated dir, a mechanism dir, the settings module or the package init. The mechanism widening pays for itself in the same check: a mechanism-dir file importing any first-party module outside `utils/` (or its own dir), or a third-party library off the everywhere-allowed list, fails; a provider importing a mechanism dir fails; a declared mechanism dir matching no file fails (a moved dir must not pass empty); an entry not strictly under `infrastructure/`, or overlapping `providers/`, `repositories/`, a generated dir or the settings module, fails. The sink failure contract is review-only.
- **Scope:** `infrastructure/`.

## CA-23 placement-manifest

- **Rule:** every hand-written source file matches exactly one declared placement (glob → role → type-name pattern). First match wins, so specific rows come first. No catch-all globs: files at a package root are listed by name. Each row's pattern must fullmatch every public top-level type in its files. No type anywhere ends in a banned suffix (default `Driver`, `Scheduler`). Every row still matches at least one file. Use cases get two rows per feature, policies first: `use_cases/<feature>/policies/*` → a closed policy ROLE-NOUN allow-list (`\w+(Renderer|Fuser|Builder|Validator|Rules)`), then `use_cases/<feature>/*` → a closed interactor VERB allow-list (`(Create|Reindex|Retrieve)\w+`). Each list is commented "a new verb / role noun is added here deliberately, in review". A project adds `\w+Coordinator` (a stateful interactor with several entry methods) and each further verb or role noun only when it has one. A policy sub-package (a multi-file builder) nests under `policies/` and gets its own row.
- **Why:** R13. Import contracts only police the folders they name, and nothing checked names. So misplaced or misnamed classes landed in chat-v2 with every gate green: `RetrievalLogWriter` at the infrastructure root (CA-22), `IndexScheduler` inside `index_sweep_coordinator.py`, and a `PeriodicSweepDriver` timer (CA-17). Each surfaced only in a later review. With a closed-world manifest, a new KIND of file fails until someone adds a row, and adding a row is visible in review. R14: `use_cases/<feature>/` then still mixed verb-named interactors (`ReindexGame`, `RetrieveObjects`, what a handler or timer calls) with the pure policies they compose (`RrfFuser`, `SynonymRules`), so its row could only say "not an adapter" and no strict name rule applied to either kind. Splitting policies into `policies/` let each row carry a closed allow-list.
- **Smell:** a file whose directory says one role and whose class name says another; a class name ending in `Driver`/`Scheduler`; a new file at a package root; a row made broad (`app/**/*.py`, `app/*.py`, `class_names: null`) to make a failure go away; an allow-list opened to `\w+` or to the category word itself (`\w+Policy`, `\w+Service`), which admits any name; a noun-named class in an interactor dir or a verb-named one in `policies/`.
- **Fix:** find the file's row (the project's `ARCHITECTURE.md` "Where does new code go"). The class name fails → rename it for its role, or move the file where that role lives (a policy → `policies/`, an interactor → the feature dir). A genuinely new verb or role noun → add it to that allow-list deliberately, in review; never replace the list with `\w+`. No row fits → STOP and ask. A genuinely new kind of file gets a new narrow row plus a docs row in the same change. Never widen an existing row, never park the file at a root. A dead row → delete it, or fix its glob if the files moved.
- **Tripwire:** directory + AST scan over the source root (generated dirs skipped). It checks four things: (a) a file that matches no row; (b) a public top-level type whose name does not fullmatch its row's pattern; (c) a type with a banned suffix; (d) a row that matches no file. Globs are repo-root relative: `*` never crosses `/`, `**` matches any depth (`app/**/__init__.py` also matches `app/__init__.py`), `?` is one non-`/` character. Config: `placements` (list of `{glob, role, class_names: regex | null}`, where null means not name-policed and `(?!)` means the file may hold no type) and `banned_type_suffixes`. With `placements` empty, the audit reports `N/A CA-23 not adopted`, like CA-18. The "no catch-all" part is review-only.
- **Scope:** all hand-written source under the source root. The `init` template ships adopted: its manifest covers its own tree.

## CA-24 sources-are-tracked (recommended)

- **Rule:** no hand-written source file under the source root, and no build file (`pyproject.toml`/`uv.lock`, `package.json`/lockfile, `go.mod`/`go.sum`, `Dockerfile`), is matched by `.gitignore`.
- **Why:** L `8d86ef2b`. chat-v2 added `providers/build/build_sha_reader.py`; the root `.gitignore:66: build` matched the package at any depth. All 860 tests were green because the file was on disk, but it was absent from every clean checkout and from the image. Review caught it; the package became `build_info/`.
- **Smell:** a package named after a build-artifact pattern (`build`, `dist`, `out`, `target`, `vendor`); a new file `git status` never lists.
- **Fix:** rename the package after what it holds (`build_info`, not `build`) or narrow the .gitignore pattern.
- **Tripwire:** one `git check-ignore --stdin -v` (without `--no-index`) from the repo root over every hand-written source file plus the build files present — py `pyproject.toml`, `uv.lock`, `Dockerfile` (`Config.build_files`); ts `package.json`, the lockfile (`package-lock.json`/`pnpm-lock.yaml`/`yarn.lock`), `tsconfig*.json`, `Dockerfile`; go `go.mod`, `go.sum`, `Dockerfile`. Only untracked ignored files are caught: git never reports a tracked file as ignored. Per ignored path: path = the file, line 0, what "`<path>` is ignored by `<source>:<line>:<pattern>`"; a `!pattern` re-include is skipped. A git failure is one `.gitignore` finding "git check-ignore failed (exit <n>): <stderr>", fix "fix the git error and rerun". N/A outside a git work tree or without git (e.g. inside the image).
- **Scope:** the source root + the build files at the project root.

## CA-25 named-predicates-over-negated-compounds (recommended)

- **Rule:** no `not (...)` / `!(...)` over an `and`/`or`: extract a named predicate (`while not self._drained()`). Never De Morgan it into `not a or not b`. Simple inline mixes (`n < m and not s`) are fine.
- **Why:** `b9ca0526`. chat-v2's write-behind loop read `while not (self._stopping.is_set() and self._queue.empty())`; it became `while not self._drained()` (+ `_idle()`). A code-shape rule, not a ring rule. It lives in this skill because agents write the shape, review misses it, and the AST check is exact.
- **Smell:** a negated parenthesised compound in a loop or guard; the same condition hand-flipped by De Morgan.
- **Fix:** a private predicate method (or local named boolean) named for the state it tests (`_drained`, `_idle`); negate the name, not the expression.
- **Tripwire:** AST — a negation whose operand (parentheses stripped) is an `and`/`or` fails. Exact, no false positives. On by default; config switch py `negated_compound_check`, ts `negatedCompoundCheck`, go `NegatedCompoundCheck` — switched off, the rule reports N/A. The De Morgan flip stays review-only: `not a or not b` is the same shape as an ordinary guard.
- **Scope:** all hand-written source (generated dirs skipped).

## CA-26 function-examples (recommended)

- **Rule:** every hand-written function and method ends its docstring (py) / doc comment (ts, go) with an example: the call with its args and kwargs, and a sample return value, in the language's standard doc-example form. Python: a PEP 257 docstring `Example:` section of doctest `>>>` lines. TypeScript: a TSDoc/JSDoc `@example` block. Go: a `// Example:` line in the doc comment, or an `ExampleXxx` test function in the package. Every parameter without a default appears (keyword-only ones by keyword); a function returning nothing (`-> None`, `void`, no results) shows no return. Pure examples run (py doctest; go `ExampleXxx` with `// Output:`). Impure ones (I/O, awaits, settings/pool/client) are marked skipped (`# doctest: +SKIP`) but still show a truthful call and a truthful sample return. Exempt: dunders/constructors, overload stubs, closures (a def inside a function body), generated dirs. Port/interface method stubs are NOT exempt: the example documents the contract.
- **Why:** U, chat-v2 2026-10-08. The user asked for every function to carry an args/kwargs/return sample so agents and reviewers can read a function's contract without tracing its callers. A sample return next to the signature is the cheapest executable documentation, and doctest keeps the pure ones honest.
- **Smell:** a docstring that explains a function in prose but never shows a call; a return type you must open three files to picture.
- **Fix:** add the Example block (Python shape: `lang/python.md` §CA-26 in Python form; TS/Go idiom: their §Checks row). Set-up lines first, then the call with every required argument, then its return on the next line. Runnable when pure; skipped on every line when impure. Read the function body and the return type before writing the sample; never invent one.
- **Tripwire:** Python: AST over every def at module level or directly in a class body (classes nest; dunders, `@overload` stubs and closures skipped). The first failing of: (a) no docstring; (b) no `Example:`/`Examples:` header line; (c) no `>>>` statement after the header calling the function (an `await` call counts; a `@property` needs an attribute access instead); (d) a parameter without a default left uncovered (self/cls aside; keyword-only ones by keyword; `*args` needs a positional beyond the declared ones, `**kwargs` an undeclared keyword); (e) no expected-output line right after the covering call, unless the return annotation is literally `None`. One finding per def, at its `def` line. On by default; config switch py `function_examples_check` — switched off, the rule reports N/A. Companion: doctest runs every unskipped example. TypeScript and Go: review-only in this revision (no checker yet). Whether a skipped sample return is truthful stays review-only in every language.
- **Scope:** all hand-written source (generated dirs skipped).

## CA-27 atomic-write-sets

- **Rule:** writes that must succeed together in ONE store go through a port method named for the business write set (`track_course_content(request)`); its adapter opens, commits and aborts the transaction. When the writes depend on reads that must happen inside the transaction, the port is a unit of work named for its work (`QuizRetakeUnitOfWork.run(work)`): the adapter hands the callback store instances already bound to the transaction, and the callback makes store calls only. No transaction handle (session, connection, `tx`) crosses a port. The port's doc comment says which methods are atomic and which are not. A store's write-conflict or transient-transaction error becomes an error in `use_cases/errors`; the interactor owns the retry policy (bounded, CA-17).
- **Why:** G `12335ad9`. gusi's learner tracking writes progress and activity (two Mongo collections) per attempt. `LearnerProgressTrackingRepository.trackCourseContent(request)` takes plain data (the documents to load and the edits to apply); the adapter loads, applies and commits inside one session and maps write conflicts to `TransactionConflictError`; `TrackLearnerCourseProgress` retries three times with backoff. Nothing in the gate asked for that shape: CA-02 skipped type-only imports, so a port taking `import type { ClientSession } from 'mongoose'` passed, and two separate repository calls with no transaction pass every check.
- **Smell:** a session or transaction parameter on a port method (even typed `unknown`); an interactor calling write methods on two repositories of one store in a row with no atomic port; `startSession`/`BEGIN` outside a repository; an HTTP call, email or queue publish inside a unit-of-work callback; a retry loop inside the adapter.
- **Fix:** name the write set and give it one port method taking a named request record (CA-11); move session handling into the adapter; translate conflicts there to a `use_cases/errors` error; retry in the interactor. Read-dependent writes → a `{Work}UnitOfWork` port whose `run` takes the callback, the bound stores in a named `{Work}Stores` record. Work that also touches another store or an outside service is a saga (CA-28); each of its steps may be one of these atomic writes, never the reverse.
- **Tripwire:** review. CA-02 catches the loudest symptom: a driver session type imported into `domain`/`use_cases`, type-only imports included. Rejected: flagging port parameters named `session`/`tx` — gusi's fellowship sessions and auth refresh sessions are business words.
- **Scope:** `use_cases/ports/`, the interactors that call them, `infrastructure/repositories/`.

## CA-28 sagas-span-stores

- **Rule:** work that spans more than one store, or a store plus an outside service (payment, file storage, mail, queue), is a saga. The interactor, verb-first and named for the work, runs named steps on the shared `SagaRunner` from `utils/saga`, injected through its constructor (CA-05) and built in `wire()`. Steps come in this order: `compensatable` (each with a `compensation` that undoes it in business terms: a refund, a delete), then at most one `pivot` (the go/no-go), then `retryable` (must eventually succeed; never undone). The runner checks that order before step 1; compensates a failure at or before the pivot, the failing step included, newest first; retries a failing compensation and still runs the rest; and returns a named outcome (`completed`, `compensated`, `compensation-failed`, `incomplete`) instead of throwing. The steps keep the contracts the runner cannot check:
  - ids and idempotency keys (`<saga id>:<step>`) are computed before step 1; actions return nothing, so a compensation never depends on its action's result;
  - every action and compensation is idempotent, and a compensation is a no-op when its action never took effect;
  - the saga id comes from the trigger (event id, request idempotency key), and a unique key on it stops a redelivery from running the work twice;
  - records the saga touches carry a pending status from the first step until the pivot or the last step: a saga has no isolation;
  - when half-done state matters, a `<Work>ReconcileTimer` in `interfaces/scheduling/` (CA-17) calls `Reconcile<Work>`, which compensates stale pending work before the pivot and reruns the retryable steps after it;
  - no saga runs inside a transaction; slow effects go last (a mail step enqueues a job); a saga whose pivot is a payment runs in a queue consumer, not inside an HTTP request;
  - compensations run outside the caller's cancellation;
  - the interactor maps `compensated` to a `use_cases/errors` error and logs `compensation-failed`/`incomplete` with the saga id and the step records.
- **Why:** G. gusi's checkout fulfilment runs after the payment provider has taken the money (the pivot is already behind it): it creates the order, grants scan credits, then mails a confirmation. Each failure is logged and the next step runs anyway, so a failed order write still grants the credits (under the session id), and the only record of what failed is a log line. The order and the credits are one store (a CA-27 write set); the mail is not, so no transaction covers the whole; the webhook can arrive more than once; and a try/catch per step is the shape the next agent copies.
- **Smell:** consecutive writes to different stores or services with try/catch-and-log between them; a hand-written undo loop; a compensation that reads its action's return value; a non-idempotent step behind a redelivered trigger; a status set only at the end; a saga inside a unit-of-work callback; a `*Saga` class beside the interactor.
- **Fix:** list the steps; classify each as compensatable, pivot or retryable; reorder so nothing irreversible (mail, a charge you cannot refund) comes before the pivot; give each port taking part an idempotency key or a caller-chosen id and a matching undo method (`put`/`delete`, `charge`/`refund`); compute ids and keys before the run; inject `SagaRunner`; map the outcome. A project without `utils/saga` copies it (and its test) from the skill's template for its language.
- **Tripwire:** review. Mechanical parts: the runner rejects a malformed step list before any side effect (`SagaShapeError`); CA-03 keeps the runner stdlib-only; CA-23 places it. Audit hint: an interactor writing through two or more ports, or through a port plus an outside service, with neither `SagaRunner` nor an atomic port (CA-27), is `REVIEW CA-28`.
- **Scope:** `use_cases/` interactors, `utils/saga`, and the ports their steps call. Durable orchestration (a workflow engine, an outbox with a saga log) is out of scope: when a project needs it, it is a provider behind a port and the steps stay the same.

## CA-29 one-composition-root-per-app

- **Rule:** every runnable app of a service (HTTP server, Lambda, queue worker, operator CLI) has its own composition root: its own builder, container, settings record and entry point. All builders implement one contract: `ContainerBuilder<C extends AppContainer> { wire(): C }`, with `AppContainer { start(); close() }`. Wiring two apps share lives in a per-feature factory (`<Feature>Factory` in `bootstrap/factories/`) that each builder calls; builders never import each other. An app's settings record validates exactly what its graph reads. An app's entry point reaches, through its transitive imports, only the modules its own graph uses.
- **Why:** G (PR #1273, steps X.1–X.5; fixed by `dbae62ac` and `29d9752f`). An operator CLI was bolted onto the Lambda builder as `ContainerBuilder.forOperatorCli()`, with override slots (`mongo?`, `legacyRuntime?: Lifecycle | null`) and a `commands` field on the Lambda `Container`. Review then found five defects, one per patch: (1) the CLI graph still opened the legacy runtime, which connected to the secrets-manager URI and ran DDL *before* the production guard, so the "refuses production" test passed for the wrong reason; (2) the CLI needed the Lambda `Env`, so the patch was `Env.forOperatorCli()`, an `Object.create(Env.prototype)` whose other getters throw: a fake settings object; (3) `wireOperatorCli()` returned a non-container shape from the Lambda builder, and the Lambda container carried `commands` and `interactors` no Lambda read; (4) `main-cli` imported the builder, which imported the legacy runtime, which imported a config module that parsed AWS settings at import time: `pnpm cli --help` crashed outside the repo while every in-repo test passed, because the repo's `.env` filled the gap; (5) the shared wiring first became a static on one builder that the other called, coupling the two roots. X.4 gave the CLI its own root; X.5 made the contract above: `LambdaContainerBuilder`, `CliContainerBuilder` + `CliContainer`, `CliEnv`, `PlatformSettingsFactory`.
- **Smell:** a static `forX()`/`wireX()` on an existing builder; an override slot only another app fills (`legacyRuntime: null`); a container field one app never reads; a nullable lifecycle; a settings object with throwing or optional getters "for the other app"; one builder importing another; an entry point that needs settings it never uses; `--help` that reads env or connects; a test that passes only with the repo's `.env` or cwd.
- **Fix:** one set of files per app: `bootstrap/<app>-container-builder` (`<App>ContainerBuilder implements ContainerBuilder<<App>Container>`), `bootstrap/<app>-container`, `<App>Env` in the settings module, `main-<app>`. Shared feature wiring moves to `bootstrap/factories/<feature>-factory`, called by every builder that needs it. Delete the override slots and container fields only the other app used. Answer help and usage errors before any settings read or connection. Order of work, file shapes and tests: `references/multiple-apps.md`.
- **Tripwire:** behaviour tests, one set per app: (a) a real-process smoke test of the entry point with `cwd` a temp dir outside the repo and only the app's declared settings in the env; (b) `wire()` from exactly those settings opens nothing and its lifecycles are exactly the app's, guard first when there is one; (c) the other app's container has no property of this one. Import contract, added by the project once it has a second app: a `bootstrap/*-container-builder` file imports no other `*-container-builder`; `main-<app>` imports only its own builder (plus types). No kit check yet: the audit reports CA-29 as **review**, reading each entry point's import closure (`lang/<lang>.md` §Checks).
- **Scope:** `bootstrap/`, the entry points, the settings module. An app is a process that runs the service's use cases. An outsider tool (§Scope: a migrator, a generator, a one-off script) is not an app: it gets no builder, container or settings record in the source root.

## CA-30 no-flag-arguments (recommended)

- **Rule:** no hand-written function, method or interface method takes a boolean parameter. Give it what the flag was worked out from (the error, the record, the optional value), a named value (an enum, a typed constant, a literal union), or split it into two functions. A boolean result is fine, and so is a boolean field of a named record.
- **Why:** U, ticket-sync 2026-12-25. The error rules read `Decide(applierError error, runWasCancelled bool)`. Both callers worked the flag out one line above the call (`errors.Is(ctx.Err(), context.Canceled)`), so half of the rule lived in two callers; a test read `Decide(err, false)`, which says nothing without opening the function; and a run past its deadline was the same `false` as a live run. It became `Decide(applierError, runContextError error)` with `ctx.Err()` at the call: the whole rule in one place, and three states of a run where the flag had two. A code-shape rule, not a ring rule. It lives in this skill because agents write the shape, review lets it through, and the AST check is exact.
- **Smell:** `f(x, true)`, `f(x, false, false)`; a parameter named `is…`, `has…`, `with…` or a past participle (`linked`, `refused`); a boolean computed one line above the call that takes it; a body that is one `if flag { … } else { … }`; a setter pair folded into one (`setOpen(open)`).
- **Fix:** the first that fits. (1) Pass the fact the flag was computed from: the context's error in place of `runWasCancelled`, the record in place of one of its boolean fields, the optional value in place of `hasValue`. (2) A named value: `LogFormatJSON` / `LogFormatText` in place of `json bool`. (3) Two functions, one per branch, when every caller passes a literal: `markOpen()` and `markClosed()`, `createIntervalJob` and `createCronJob`. (4) A private helper with one caller is inlined, and the boolean becomes a local. Never hide the flag in a one-field options record, and never trade it for a nullable or an integer that still means yes or no.
- **Tripwire:** AST. Every function and method declaration and every method of an interface (py: every `def` at module level or directly in a class body, Protocol and ABC stubs included; ts: function declarations, methods, constructors and their parameter properties, method signatures of interfaces and type literals, and a function expression or arrow function that is the initializer of a variable or of a class property) fails for each parameter that is boolean: go `bool`, `*bool` or `...bool`; py an annotation that is `bool`, `bool | None` or `Optional[bool]`, or a default that is the literal `True` or `False`; ts a type that is `boolean` (alone, or in a union with `undefined` / `null`, or optional), or a default that is the literal `true` or `false`. Positional and keyword-only parameters alike. One finding per parameter, at the function's line, naming the function and the parameter. Not flagged: a result; a struct, class or record field; a parameter whose type is a function that takes a boolean (the callback's signature is its caller's); a closure, a function literal or a callback written inline as an argument; py a property setter (`@x.setter`) and an `@overload` stub; ts a `set` accessor and a property whose type is a function (`onDone: (ok: boolean) => void`; write a port's method as a method signature). Exact, no false positives. On by default; config switch py `flag_argument_check`, ts `flagArgumentCheck`, go `FlagArgumentCheck` (JSON `flag_argument_check`): switched off, the rule reports N/A. A method that must keep a boolean parameter because an outside interface declares it gets an entry in the project's exceptions list, with its reason and owner.
- **Scope:** all hand-written source (generated dirs skipped), as CA-25. The go kit never parses a `_test.go` file; the py and ts kits scan every file under the source root, a test file kept there included.

---

## CA-31 no-scaffolding-tests (recommended)

- **Rule:** when a change is finished, delete the tests that only helped while it was written and cannot fail when logic goes wrong. The rule applies after the implementation, at review, before the merge. While the code is being written no test is restricted: write whatever helps, the rule removes it later.
- **Why:** U, ticket-sync 2026-12-25. The integration suite summed to 532 s and one package, the scenarios through the fully wired worker, was 395 s of it (74%, 89 tests, none above 21 s: no slow test to fix, only many of them). Of 1,276 top-level tests about 280 were tests of the test fakes themselves. The owner's words: "test only helped during development time, never help to test if logic went wrong, like the bootstrap, container builder etc, I expect they once go right after development never go wrong"; and of the fakes' own tests and the fake-and-repository agreement tests: "they share the rule". A mistake in wiring is seen by the compiler, by the first start of the app, or by any behaviour test that runs through the same code; a test that restates it costs run time and review time for as long as the code lives.
- **Smell:** a test named for construction or wiring ("the builder registers X", "the provider gets the timeout", "wire gives the poll its settings", "New… returns what it was given"); a test of a constructor, a getter, a zero value or a `String()` form; a `_test` file inside a fakes package (the fake's own methods, failure switches, recorded calls); a test that runs one table on a fake and on the real repository to show they agree; a test of a test helper; a scenario through the whole app whose only point is that a setting or a collaborator arrives, or that repeats a case a lower test already proves; a suite whose time is mostly start-up.
- **Fix:** a pass over the tests at review, never earlier. For each test, name the logic mistake that would make it fail: a wrong rule or decision, a wrong order of writes, a wrong state left after a failure, a wrong statement on the real database, a wrong request or error mapping to an outside system, a secret printed. A test with no such mistake goes, with the helpers, fixtures and files it leaves unused; a doc that cites it is corrected in the same commit (cite the kept test that proves the fact, or say plainly that none does). The deletions are their own commit, separate from the change's.
- **Tripwire:** review-only. Whether a test guards a decision is a judgement no AST can make. The pass belongs to the simplification review of a change (a dedicated reviewer where the project has one): it reports each test with what it asserted and why no logic mistake can fail it, and the deletions go through the same path as any other fix.
- **Scope:** the test files of the source root and of the entry points. Never deleted under this rule: this rulebook's own tripwires (the architecture tests, the docs check, a leak check), a test a project rule file names as the enforcement of a rule, and any test of a decision the product makes, however small.

---

## Tripwire hygiene (applies to every check above)

- A tripwire lands in the SAME commit as its rule.
- Scan by ring directory glob; assert the glob matched ≥1 file (a moved directory must fail, not pass empty).
- A derived guard set asserts it still contains the original offender (CA-14 pattern).
- Mutation-verify once: re-introduce the original offender, see it fail naming `file:line`, revert.
- Failure message states the rule id, the offender `file:line`, and the fix in one line.
- Allow-lists default to empty; each entry carries a reason + owner; an entry that no longer matches anything fails ("delete this exception").
- **Moves change what a directory-scoped tripwire sees — in both directions.** Code moved INTO a scanned ring can trip a check that never saw it (chat-v2: a synchronous parse loop moved into `use_cases/` tripped CA-17). Code moved OUT of a scanned ring silently leaves the check (chat-v2: the corpus builder, the main composer of object ids, left `domain/` and the id-grammar check would have scanned nothing it cared about). For every move, list the directory-scoped checks on both sides; widen a scope when its main target leaves it.
- **A tripwire that fires on a move is a finding, not an obstacle.** Never narrow a check to exempt the moved code. If the check is wrong, sharpen it toward the real shape and prove on a probe file that it still fails on the original offender AND on the closest evasion (CA-17: a daemon with a `break`). A delegated agent must stop and report instead of editing the check.
- **A docstring that justifies a file's location is a finding.** "Sits here because X may not import Y" means the file found a gap between contracts (CA-22: `RetrievalLogWriter` at the infrastructure root). Close the gap; do not document it.
