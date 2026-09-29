# Project doc templates

Written INTO the target project by `init` (step 4) and `refactor` (step 7). Fill every `<…>`;
delete rows that do not apply. Rule text stays in this skill's `references/rules.md` — the project
doc carries ids + one line each, so it cannot drift from the rulebook.

## (a) `docs/architecture.md`

```markdown
# Architecture

Clean Architecture with constructor DI. Dependencies point inward; checks are mechanical and run
in the normal test suite.

## Rings

| Ring | Directory | Holds | May import |
|---|---|---|---|
| utils | `<src>/utils/` | pure generic helpers, one category per file | stdlib |
| domain | `<src>/domain/` | entities, rules | stdlib, utils<, allowed libs> |
| use_cases | `<src>/use_cases/` | interactors in `<feature>/`; the pure policies they compose in `<feature>/policies/`; `ports/` (interfaces + records); `dto/`; `config`; `errors` | domain, utils |
| interfaces | `<src>/interfaces/` | handlers, guards, error mappers; `<trigger>/` (e.g. `scheduling/`): timers / queue consumers calling inward | use_cases (not ports), domain, utils, <web framework> |
| infrastructure | `<src>/infrastructure/` | `providers/`, `repositories/`, `<generated>/`, `<mechanism dirs>/`, the settings module — nothing else | use_cases, domain, utils; SDKs in providers only |
| bootstrap | `<src>/bootstrap/` | `wire()`, `Container` (start/aclose), `Server` | everything |
| main | `<entry file>` | load settings once, run Server | bootstrap |

Ports live in `<src>/use_cases/ports/`. Null Objects live beside their port.

## Where does new code go

One row per KIND of file. It mirrors the `placements` manifest (CA-23) row for row. A new kind of file needs a row here AND in the manifest, in the same change.

| Placement glob | Role | Type names |
|---|---|---|
| `<src>/use_cases/<feature>/policies/*.<ext>` | a feature's pure policies (no IO; constructor takes collaborators) | role noun from the closed policy allow-list (`*Renderer`, `*Fuser`, `*Builder`, `*Validator`, `*Rules`…) |
| `<src>/use_cases/<feature>/*.<ext>` | a feature's interactors: what a handler or timer calls | verb-first from the closed interactor allow-list (`CreateGreeting`); `*Coordinator` for a stateful interactor with several entry methods, only once the project has one |
| `<src>/use_cases/ports/*.<ext>` | port interfaces + crossing records + Null Objects | the abstraction (`GreetingStore`, `NoNotifier`) |
| `<src>/interfaces/http/handlers/*.<ext>` | route-owning handlers | `*Handler` |
| `<src>/interfaces/scheduling/*.<ext>` | timers / queue consumers calling inward | `*Timer`, `*Consumer` |
| `<src>/infrastructure/providers/<tech>/*_provider.<ext>` | service lifecycle owner, sole SDK/settings reader | `*Provider` |
| `<src>/infrastructure/repositories/<tech>/*_repository.<ext>` | port over a provider | `<Tech><Thing>Repository` |
| <`<src>/infrastructure/<mechanism>/*.<ext>`> | <tech-agnostic mechanism (declared in `mechanism_dirs`, RP-8); stdlib-only; composed by repositories only> | <the mechanism + its sink Protocol (`WriteBehindBuffer`, `BatchSink`)> |
| <`<src>/infrastructure/repositories/<mechanism>/*.<ext>`> | <adapter composing the mechanism: `<mechanism>_<thing>_repository` + `*_sink` adapting to a consumer-owned store Protocol> | <`<Mechanism><Thing>Repository`, `*Sink`, `*Store`> |
| <…> | <…> | <…> |

No row fits → STOP and ask. Never park a file at a package root and never widen a row.

## Rules in force

| Id | Rule (one line) |
|---|---|
| CA-01 dependency-rule | imports point inward; interfaces ⟂ infrastructure |
| CA-02 framework-free-core | domain/use_cases import stdlib + project + allow-list only |
| CA-03 utils-at-the-bottom | utils is stdlib-only, imports no ring |
| CA-04 ports-owned-inward | use cases reach out only via ports; ports own crossing records; DTOs to handlers |
| CA-05 constructor-injection | collaborators arrive via constructor; never constructed inside |
| CA-06 no-free-functions | free functions only: utils helpers, constructors, entry point |
| CA-07 providers-and-repositories | providers open services + read settings; repositories implement ports over them; a repository never imports a sibling repository (consumer-owned Protocol instead) |
| CA-08 config-as-values | settings read in providers/bootstrap only; inner rings get config records |
| CA-09 no-service-locator | no state-bag / container lookups |
| CA-10 fail-loud-boot | no import guards, no degraded mode |
| CA-11 named-port-shapes | no tuples across ports |
| CA-12 read-ports-directly | no literal-name reflective reads of owned ports |
| CA-13 null-object-not-null | no nullable collaborators; Null Object + one branch in wire() |
| CA-14 probe-through-ports | composition root: lifecycle only, questions via ports |
| CA-15 composition-root-wires | wire() opens nothing; Container.start() opens; aclose() reverses |
| CA-16 handlers-take-interactors | handlers never import ports |
| CA-17 triggers-outside-use-cases | loops that wait on the clock are triggers in `interfaces/<trigger>/` (`<Thing>Timer`), call inward; a `break` does not exempt |
| <CA-18 queries-outside-code> | <SQL only in `<queries dir>`, compiled by `<generator>`> |
| <CA-19 support-helpers-typechecked> | <`<support dir>` type-checked in the unit suite> |
| CA-20 domain-holds-enterprise-knowledge | domain = entities, value objects, id spellings; pipeline policy lives in `use_cases/<feature>/policies/` |
| CA-21 adapters-take-data-not-policy | providers/repositories import only use-case ports/dto/errors/config; the interactor passes WHAT, the adapter decides HOW |
| CA-22 infrastructure-holds-only-adapters | infrastructure holds only `providers/`, `repositories/`, generated code, declared mechanism dirs and settings; nothing loose at its root; a mechanism is stdlib-only (+ everywhere list), imports nothing first-party but `utils/`, and is composed by repositories only |
| CA-23 placement-manifest | every source file matches one placement row (glob → role → type-name pattern); no `*Driver`/`*Scheduler` types; no dead rows |
| CA-24 sources-are-tracked | no source or build file matched by `.gitignore`; name packages after what they hold (`build_info`, not `build`) |
| CA-25 named-predicates-over-negated-compounds | no `not (...)`/`!(...)` over and/or: a named predicate, never a De Morgan flip |

Full text, incidents and exemptions: the `clean-arch` skill, `references/rules.md`.

## Running the checks

- Everything: `<test command>`
- Architecture only: `<arch test command>`
- Import contracts: `<import contract command>`

## Registration points (this project)

A new component inside an existing ring needs no config. Only these edits touch check config:

| Id | When | Edit |
|---|---|---|
| RP-1 | new ring / top-level package | `<ring registry file>` |
| RP-2 | third-party lib in a restricted ring | `<allow-list file>` |
| RP-3 | tolerated exception | `<exceptions file>` (reason + owner required) |
| RP-4 | ratchet baseline (refactor only) | `<baseline file>` — shrink-only |
| RP-5 | wiring module moved | `<arch test file>` `WIRING_MODULE` |
| RP-6 | new generated dir | `<arch test file>` `GENERATED_DIRS` |
| RP-7 | new kind of file | `<arch test file>` `placements` + "Where does new code go" above |
| RP-8 | new mechanism dir | `<arch test config>` `mechanism_dirs` (strictly under `infrastructure/`, disjoint from providers/repositories/generated/settings) |

## Tolerated exceptions

| Rule | Path[:symbol] | Reason | Owner |
|---|---|---|---|
| <CA-05> | <path:_PerCallState> | <private per-call state, built per invocation> | <name> |

## Enforcement decisions

| Date | Choice (pre-commit / CI / both / tests only) | Files written | Uninstall |
|---|---|---|---|
| <YYYY-MM-DD> | <choice> | <files> | <command> |
```

## (b) Agent rules file — `CLAUDE.md` / `AGENTS.md` at the SERVICE root (≤40 lines)

Why: R13. chat-v2's placement rules lived in the README, and nothing made an agent read them, so
misplaced files kept landing with every gate green. Agents load `CLAUDE.md`/`AGENTS.md` without
being asked. Write the file the agent reads (`CLAUDE.md` for Claude Code, `AGENTS.md` for the
others; when both are used, make one a one-line pointer to the other). If the file exists, append
this as a section and do not rewrite what is there.

When the service is nested (monorepo), also add ONE line to the repo-root `CLAUDE.md`/`AGENTS.md`:
`Working in <service>/: read and follow <service>/CLAUDE.md (architecture rules, mandatory).`

```markdown
# <service> — agent rules (mandatory)

<Language> service, Clean-Architecture rings. Source of truth: `docs/architecture.md` (rings, "Where does new code go", registration points). Rule ids `CA-xx` come from the `clean-arch` skill. <Bug shapes: `<lessons file>`.>

## Ring map (imports point inward only)
- `<src>/utils/` (0, stdlib) → `<src>/domain/` (1) → `<src>/use_cases/` (2: `<feature>/` interactors, `<feature>/policies/` pure policies, `ports/`, `dto/`, `config`, `errors`)
- `<src>/interfaces/` (3: `http/`, `scheduling/` — entry points that call use cases)
- `<src>/infrastructure/` (sibling of interfaces; neither imports the other): `providers/`, `repositories/`, <generated dir>, <mechanism dirs>, settings — nothing else at its root
- `<src>/bootstrap/` (composition root) → `<entry file>`

## Placement
- Before creating any file, class or module: find its row in `docs/architecture.md` "Where does new code go" and state the row in your plan/report.
- No row fits → STOP and ask the user. Never park a file at a package root, never add an exemption, never widen a check, contract or placement row.
- A new kind of file needs a new docs row AND a new `placements` row in `<arch test file>`, in the same change.
- A docstring/comment explaining why a file lives where it does is itself a finding — stop and report it.
- An adapter needing another store's capability → a narrow interface owned by the consumer, satisfied structurally by the concrete repository, wired in `<wiring module>` — never an import of it; a repository never imports a sibling repository.
- <Mechanism dirs (`<mechanism dirs>`): stdlib-only, composed by repositories only; a provider never imports one.>

## Naming
- Handlers `*Handler`; triggers `*Timer` / `*Consumer` in `<src>/interfaces/scheduling/` (never `*Driver` / `*Scheduler`).
- Providers `*Provider` in `providers/<tech>/`; repositories `<Tech><Thing>Repository` in `repositories/<tech>/`.
- Interactors in `<src>/use_cases/<feature>/`, named verb-first (`CreateGreeting`); pure policies in `<src>/use_cases/<feature>/policies/`, named for their role noun (`GreetingRenderer`). Never a `*Policy`/`*Service` catch-all.
- The interactor verbs and policy role nouns are closed allow-lists in `<arch test file>`. A new verb or noun is added there deliberately, in review — never widened to `\w+`.
- Ports name the abstraction, never the technology.
- File name = the main type's name in the language's file-name case.

## Collaborators
- Collaborators arrive through constructors; `wire()` builds the graph and opens nothing. Settings and SDK imports only in `providers/`. Handlers take use cases, never ports.

## Gate
`<arch test command>` (also part of `<test command>`).
- <Enforced by the Stop/SubagentStop hook (`scripts/arch-gate.sh`): you cannot finish while it is red.>
- A tripwire fails → STOP and report it verbatim. Never narrow, skip or exempt it, and never edit the check to make your change pass.
- <Audit: `<audit command>` (expect: <N/A list>, e.g. `N/A CA-18`, `N/A CA-23` when the manifest lives in a project test).>
- Comments terse: what + params + load-bearing contract; no plan/revision/refactor-history citations.
- No `not (...)` over an `and`/`or` (TS/Go: `!(...)` over `&&`/`||`): extract a named predicate (`while not self._drained()` / `while (!this.drained())`). Never De Morgan it into `not a or not b` / `!a || !b`. Simple inline mixes (`n < max and not stopping`) are fine.
```

Before writing it, fill every `<…>`. Delete the hook line if the stop-gate was not installed, the
audit line if the project runs the kit checks as its own arch test, the mechanism line if it has no
mechanism dir, and drop rings the project does not have. An adopter that enforces its placement
manifest in its own test sees `N/A CA-23` from the audit; expected — list it in the audit line. Keep the file to 40 lines or fewer: it is loaded into every
agent turn.
