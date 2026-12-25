# Architecture

Clean Architecture with constructor DI. Dependencies point inward; checks are mechanical and run
in the normal test suite. Features: [docs/product-specs/index.md](docs/product-specs/index.md).
Transitional items and debt: [docs/exec-plans/tech-debt-tracker.md](docs/exec-plans/tech-debt-tracker.md).

## Rings

| Ring | Directory | Holds | May import |
|---|---|---|---|
| utils | `src/utils/` | pure generic helpers and generic control flow (`saga`), one category per file | stdlib, `zod` (everywhere list) |
| domain | `src/domain/` | entities and value objects with the guards that keep them valid; domain errors (`errors/`) | stdlib, utils, `zod` |
| use-cases | `src/use-cases/` | interactors in `<feature>/`; the pure policies they compose in `<feature>/policies/`; `ports/` (interfaces + records); `dto/` | domain, utils, `zod` |
| interfaces | `src/interfaces/` | HTTP handlers (`http/handlers/`) | use-cases (not ports), domain, utils, `fastify`, `fastify-plugin`, `zod` |
| infrastructure | `src/infrastructure/` | `providers/`, `repositories/`, the settings module `env.ts` — nothing else | use-case ports/dto/errors/config, domain, utils; SDKs in providers only |
| bootstrap | `src/bootstrap/` | `ContainerBuilder.wire()`, `Container` (start/close), `Server`; feature factories, when wiring is split by feature, in `bootstrap/factories/` | everything |
| main | `src/main.ts` | load settings once, run Server | bootstrap, settings |

Ports live in `src/use-cases/ports/`. Null Objects live beside their port.

## Where does new code go

One row per KIND of file. It mirrors `PROJECT_PLACEMENTS` in `tests/architecture/arch-checks.ts` (CA-23) row for row, in the same order; first match wins. A new kind of file needs a row here AND in the manifest, in the same change.

| Placement glob | Role | Type names |
|---|---|---|
| `src/main.ts` | entry point | free-form |
| `src/bootstrap/container-builder.ts` | composition root | `ContainerBuilder`, `ContainerBuilderFactories` |
| `src/bootstrap/container.ts` | container | `Container`, `ContainerDeps`, `Lifecycle` |
| `src/bootstrap/server.ts` | server lifecycle | `Server` |
| `src/utils/saga.ts` | saga runner: generic control flow, stdlib only (CA-28) | `Saga*`, `RetryPolicy` |
| `src/utils/*.ts` | pure helpers (free functions) | free-form |
| `src/domain/entities/*.ts` | entity | any PascalCase name |
| `src/use-cases/dto/*.ts` | what handlers get back | `*Request`, `*Response` |
| `src/use-cases/ports/*.ts` | port interfaces + crossing records + Null Objects | the abstraction (`GreetingStore`, `NoNotifier`) |
| `src/use-cases/*/policies/*.ts` | a feature's pure policies, closed role-noun list | `*Renderer` |
| `src/use-cases/*/*.ts` | a feature's interactors, closed verb list | `Create*` |
| `src/infrastructure/env.ts` | settings | `Env` |
| `src/infrastructure/providers/*/*-provider.ts` | service lifecycle owner, sole SDK/settings reader | `*Provider`, `FetchLike` |
| `src/infrastructure/repositories/*/*-repository.ts` | port over a provider | `*Repository` |
| `src/interfaces/http/handlers/*.ts` | route-owning handlers | `Handler`, `*Handler` |

No row fits → STOP and ask. Never park a file at a package root and never widen a row.

### Outside the source root

The rings and the manifest cover `src/` only (the skill's `rules.md` §Scope). A tool that runs no use
case of the core (a schema migrator, a generator, a one-off script) calls its libraries directly:
no port, interactor, provider or placement row. One row per kind; work that needs a rule the core
owns goes in the rings instead.

| Path | Holds | Notes |
|---|---|---|
| `src/main.ts` | the entry point: load settings once, wire, run | thin: the work is in the rings |

Writes that must succeed together: one store with the write set known up front → a port method named for
the write set (CA-27); one store with writes that depend on reads inside the transaction → a
`<Work>UnitOfWork` port; several stores, or a store plus an outside service → a saga interactor on
`SagaRunner` (CA-28), each step one port call, which may itself be an atomic write.

## Rules in force

| Id | Rule (one line) |
|---|---|
| CA-01 dependency-rule | imports point inward; interfaces ⟂ infrastructure |
| CA-02 framework-free-core | domain/use-cases import stdlib + project + allow-list only |
| CA-03 utils-at-the-bottom | utils is stdlib-only, imports no ring |
| CA-04 ports-owned-inward | use cases reach out only via ports; ports own crossing records; DTOs to handlers |
| CA-05 constructor-injection | collaborators arrive via constructor; never constructed inside |
| CA-06 no-free-functions | free functions only: utils helpers, constructors, entry point |
| CA-07 providers-and-repositories | providers open services + read settings; repositories implement ports over them; a repository never imports a sibling repository |
| CA-08 config-as-values | settings read in providers/bootstrap only; inner rings get config records |
| CA-09 no-service-locator | no state-bag / container lookups |
| CA-10 fail-loud-boot | no import guards, no degraded mode |
| CA-11 named-port-shapes | no tuples across ports |
| CA-12 read-ports-directly | no literal-name reflective reads of owned ports |
| CA-13 null-object-not-null | no nullable collaborators; Null Object + one branch in wire() |
| CA-14 probe-through-ports | composition root: lifecycle only, questions via ports |
| CA-15 composition-root-wires | wire() opens nothing; Container.start() opens; close() reverses |
| CA-16 handlers-take-interactors | handlers never import ports |
| CA-17 triggers-outside-use-cases | loops that wait on the clock are triggers in `interfaces/<trigger>/` (`<Thing>Timer`), call inward; a `break` does not exempt |
| CA-18 queries-outside-code | N/A (no SQL) |
| CA-19 support-helpers-typechecked | `tests/` type-checked by `npm run typecheck` |
| CA-20 domain-holds-enterprise-knowledge | domain = entities and value objects with the guards for their own invariants, domain errors, id spellings; pipeline policy lives in `use-cases/<feature>/policies/` |
| CA-21 adapters-take-data-not-policy | providers/repositories import only use-case ports/dto/errors/config; the interactor passes WHAT, the adapter decides HOW |
| CA-22 infrastructure-holds-only-adapters | infrastructure holds only `providers/`, `repositories/`, generated code, declared mechanism dirs and settings; nothing loose at its root |
| CA-23 placement-manifest | every source file matches one placement row (glob → role → type-name pattern); no `*Driver`/`*Scheduler` types; no dead rows |
| CA-24 sources-are-tracked | no source or build file matched by `.gitignore`; name packages after what they hold (`build-info`, not `build`) |
| CA-25 named-predicates-over-negated-compounds | no `!(...)` over `&&`/`||`: a named predicate, never a De Morgan flip |
| CA-27 atomic-write-sets | one store's write set = one port method; the adapter owns the transaction; no session crosses a port; conflicts → a use-case error, retried by the interactor |
| CA-28 sagas-span-stores | work across stores/services = a saga on `SagaRunner`: compensatable → pivot → retryable; idempotent keyed steps; pending status; reconciliation when half-done state matters |
| CA-30 no-flag-arguments | no boolean parameter: pass the fact behind the flag, a named value, or split the function |
| CA-31 no-scaffolding-tests | once a change is finished (never while it is written): no test that only shows something was built or wired, none of a fake or helper itself, none that a fake and the real adapter agree |

Full text, incidents and exemptions: the `clean-arch` skill, `references/rules.md`.

## Running the checks

- Everything: `npm test && npm run typecheck`
- Architecture only: `npm run arch` (the CLI) or `npx vitest run tests/architecture`
- Docs check: `npm run docs` (the CLI) or `npx vitest run tests/docs`

## Registration points (this project)

A new component inside an existing ring needs no config. Only these edits touch check config, all in `tests/architecture/arch-checks.ts`:

| Id | When | Edit |
|---|---|---|
| RP-1 | new ring / top-level package | `defaultConfig()` `archRings` |
| RP-2 | third-party lib in a restricted ring | `thirdpartyAllow` / `thirdpartyAllowEverywhere` (reason + owner) |
| RP-3 | tolerated exception | `archExceptions` (reason + owner required) |
| RP-4 | ratchet baseline (refactor only) | `arch-baseline.txt` — shrink-only |
| RP-5 | wiring module moved | `wiringModule` |
| RP-6 | new generated dir | `generatedDirs` |
| RP-7 | new kind of file | `PROJECT_PLACEMENTS` + "Where does new code go" above |
| RP-8 | new mechanism dir | `mechanismDirs` (strictly under `infrastructure/`, disjoint from providers/repositories/generated/settings) |

## Tolerated exceptions

| Rule | Path[:symbol] | Reason | Owner |
|---|---|---|---|

None.

## Enforcement decisions

| Date | Choice (pre-commit / CI / both / tests only) | Files written | Uninstall |
|---|---|---|---|
| <YYYY-MM-DD> | tests only | — | — |
