# Project doc templates

The repository knowledge base `init` (step 5) and `refactor` (steps 0 and 7) write INTO the target
project: `AGENTS.md` is a short map, `docs/` is the system of record, and the docs check
(`lang/<lang>.md` §Docs check) keeps it complete, linked and fresh. Each language template ships the
layout filled for its example service; rewrite every file for the project from the templates below.
Fill every `<…>`; delete rows that do not apply. Rule text stays in this skill's
`references/rules.md` — project docs carry ids + one line each, so they cannot drift from the rulebook.

## Layout

```
AGENTS.md                      (a) map, ≤150 lines (aim ~100): what, how to work, where next, the gate
CLAUDE.md                      (b) mandatory agent rules, ≤40 lines; imports AGENTS.md
ARCHITECTURE.md                (c) rings, "Where does new code go", rules in force, registration points
docs/
├── README.md                  (d) index: every top-level doc and folder, one line each
├── design-docs/
│   ├── index.md               (e) catalogue: doc, decision, status, last verified
│   ├── core-beliefs.md        (e) agent-first operating principles
│   └── <decision>.md          (e) one per durable design decision
├── exec-plans/
│   ├── active/<plan>/         (f) plan.md, STATUS.md, LESSONS.md, packets/
│   ├── completed/<plan>/      (f) finished plans, moved (git mv), never deleted
│   └── tech-debt-tracker.md   (g) known debt + transitional items, one row each
├── generated/README.md        (h) generated docs + how to regenerate (freshness-checked)
├── product-specs/index.md     (i) features: what, where in the code, entry points
├── references/index.md        (j) external reference material for agents
├── legacy/index.md            (n) refactor only: the pre-existing docs, frozen
├── PLANS.md                   (f) how plans work; active and completed plans
├── QUALITY_SCORE.md           (k) grade per area + tracked gaps
├── RELIABILITY.md             (l) runtime invariants and what enforces each
└── SECURITY.md                (m) security model + findings
```

An empty `active/` or `completed/` holds a `.gitkeep`. Nested service (monorepo): every file above
sits at the SERVICE root, and the repo root gets ONE line in its `CLAUDE.md`/`AGENTS.md`:
`Working in <service>/: read and follow <service>/CLAUDE.md (architecture rules, mandatory).`

## Rules (every file)

- **One fact, one home.** Each fact lives in one doc; every other doc links to it. A table that mirrors config (placement manifest, registration points, exceptions) says so and changes in the same commit as the config.
- **Progressive disclosure.** `AGENTS.md` → `docs/README.md` → folder index → doc. A new doc is linked from its folder index in the same change; the docs check fails an orphan.
- **Pointers are relative markdown links** (`[PLANS.md](docs/PLANS.md)`), so the docs check resolves them; a path in backticks is not checked.
- **Docs change with the code they describe**, in the same commit; doc-gardening (§Doc-gardening) catches what slipped.
- **Moves keep history** (`git mv`). Text leaving `AGENTS.md` lands in a named doc; nothing is lost.
- **Existing files.** An existing `CLAUDE.md` gets the rules appended as a section; keep what is there. An existing `AGENTS.md` manual moves into the docs that own its content (refactor: into `docs/legacy/`), and `AGENTS.md` becomes the map. A `docs/architecture.md` written by an earlier version of this skill becomes `ARCHITECTURE.md` (`git mv`); its transitional items move to the tech-debt tracker.

## (a) `AGENTS.md` — the map

```markdown
# <service> — agent map

<One paragraph: what the service does, for whom, how it runs (runtime, deploy target).>

Mandatory rules: [CLAUDE.md](CLAUDE.md), read before any change. Rings and where new code goes:
[ARCHITECTURE.md](ARCHITECTURE.md). Everything else: [docs/README.md](docs/README.md).

## How to work

1. Before creating a file, find its row in [ARCHITECTURE.md](ARCHITECTURE.md) "Where does new code go"; no row fits → stop and ask.
2. Work spanning more than one commit gets an exec plan: [docs/PLANS.md](docs/PLANS.md).
3. Behaviour changes are explicit: in the plan or the commit message, never hidden in a refactor.
4. A fact changes → its doc changes in the same commit. One fact, one home: link, don't copy.
5. Finish only with the gate green.

## Commands

| What | Command |
|---|---|
| Install | `<install>` |
| The gate (everything) | `<test command>` |
| Architecture only | `<arch test command>` |
| Docs check | `<docs check command>` |
| Run locally | `<run command>` |

## Repo map

| Path | Holds |
|---|---|
| `<src>/` | the rings ([ARCHITECTURE.md](ARCHITECTURE.md)) |
| `<arch test dir>/` | architecture checks |
| `<docs check dir>/` | docs check |
| `<other test dirs>/` | <unit / functional suites> |
| `docs/` | the system of record ([docs/README.md](docs/README.md)) |

## Where to look next

| Question | Doc |
|---|---|
| Why is it built this way? | [docs/design-docs/index.md](docs/design-docs/index.md) |
| What is in flight? | [docs/PLANS.md](docs/PLANS.md) |
| What debt is known? | [docs/exec-plans/tech-debt-tracker.md](docs/exec-plans/tech-debt-tracker.md) |
| What does feature X do? | [docs/product-specs/index.md](docs/product-specs/index.md) |
| What must stay true at runtime? | [docs/RELIABILITY.md](docs/RELIABILITY.md) |
| Security model and findings | [docs/SECURITY.md](docs/SECURITY.md) |
| How good is area X? | [docs/QUALITY_SCORE.md](docs/QUALITY_SCORE.md) |
| Library / API notes | [docs/references/index.md](docs/references/index.md) |

## Doc-gardening

<Cadence, e.g. every two weeks and before a release>: run `/doc-gardening` (`.claude/commands/doc-gardening.md`); it fixes drifted docs only and reports.
```

Only what every task needs; detail goes to the doc that owns it. ≤150 lines (aim ~100): the docs
check caps it, and it must link `docs/README.md` and `ARCHITECTURE.md`.

## (b) `CLAUDE.md` — agent rules (mandatory, ≤40 lines)

Why: R13. chat-v2's placement rules lived in the README, and nothing made an agent read them, so
misplaced files kept landing with every gate green. Agents load `CLAUDE.md`/`AGENTS.md` without
being asked. `CLAUDE.md` holds the mandatory rules; its last line `@AGENTS.md` makes Claude Code
import the map into every turn. Agents that read only `AGENTS.md` reach the rules through its first
link. If `CLAUDE.md` exists, append this as a section and do not rewrite what is there.
A refactor writes it at step 0 with the rules known then, refines it in the commit that enforces
each new rule, and finalises it at step 7 (`references/refactor-playbook.md`).

```markdown
# <service> — agent rules (mandatory)

<Language> service, Clean-Architecture rings. Source of truth: [ARCHITECTURE.md](ARCHITECTURE.md) (rings, "Where does new code go", registration points); map: [AGENTS.md](AGENTS.md). Rule ids `CA-xx` come from the `clean-arch` skill. <Bug shapes: [<lessons file>](<lessons file>).> The rings govern `<src>/` only: a tool outside it that runs no use case (a migrator, a generator, a script) calls its libraries directly, with no port, provider or placement row (ARCHITECTURE.md "Outside the source root").

## Ring map (imports point inward only)
- `<src>/utils/` (0, stdlib) → `<src>/domain/` (1) → `<src>/use_cases/` (2: `<feature>/` interactors, `<feature>/policies/` pure policies, `ports/`, `dto/`, `config`, `errors`)
- `<src>/interfaces/` (3: `http/`, `scheduling/` — entry points that call use cases)
- `<src>/infrastructure/` (sibling of interfaces; neither imports the other): `providers/`, `repositories/`, <generated dir>, <mechanism dirs>, settings — nothing else at its root
- `<src>/bootstrap/` (composition root) → `<entry file>`

## Placement
- Before creating any file, class or module: find its row in ARCHITECTURE.md "Where does new code go" and state the row in your plan/report.
- No row fits → STOP and ask the user. Never park a file at a package root, never add an exemption, never widen a check, contract or placement row.
- A new kind of file needs a new ARCHITECTURE.md row AND a new `placements` row in `<arch test file>`, in the same change.
- A docstring/comment explaining why a file lives where it does is itself a finding — stop and report it.
- An adapter needing another store's capability → a narrow interface owned by the consumer, satisfied structurally by the concrete repository, wired in `<wiring module>` — never an import of it; a repository never imports a sibling repository.
- <Mechanism dirs (`<mechanism dirs>`): stdlib-only, composed by repositories only; a provider never imports one.>

## Naming
- Handlers `*Handler`; triggers `*Timer` / `*Consumer` in `<src>/interfaces/scheduling/` (never `*Driver` / `*Scheduler`).
- Providers `*Provider` in `providers/<tech>/`; repositories `<Tech><Thing>Repository` in `repositories/<tech>/`.
- Interactors in `<src>/use_cases/<feature>/`, named verb-first (`CreateGreeting`); pure policies in `<src>/use_cases/<feature>/policies/`, named for their role noun (`GreetingRenderer`). Never a `*Policy`/`*Service` catch-all.
- The interactor verbs and policy role nouns are closed allow-lists in `<arch test file>`. A new verb or noun is added there deliberately, in review — never widened to `\w+`.
- Ports name the abstraction, never the technology. File name = the main type's name in the language's file-name case.

## Collaborators
- Collaborators arrive through constructors; `wire()` builds the graph and opens nothing. Settings and SDK imports only in `providers/`. Handlers take use cases, never ports.
- Writes that must succeed together in one store: one port method named for the write set; the adapter owns the transaction and no session crosses a port (CA-27).
- Work spanning stores or services: a saga on `SagaRunner` (`<src>/utils/saga`) — compensatable steps, at most one pivot, retryable steps; ids and idempotency keys computed before step 1 (CA-28).

## Gate
`<arch test command>` and `<docs check command>` (both part of `<test command>`).
- <Enforced by the Stop/SubagentStop hook (`scripts/arch-gate.sh`): you cannot finish while it is red.>
- A tripwire fails → STOP and report it verbatim. Never narrow, skip or exempt it, and never edit the check to make your change pass.
- <Audit: `<audit command>` (expect: <N/A list>, e.g. `N/A CA-18`, `N/A CA-23` when the manifest lives in a project test).>
- Comments terse: what + params + load-bearing contract; no plan/revision/refactor-history citations.
- No `not (...)` over an `and`/`or` (TS/Go: `!(...)` over `&&`/`||`): extract a named predicate (`while not self._drained()` / `while (!this.drained())`). Never De Morgan it into `not a or not b` / `!a || !b`. Simple inline mixes (`n < max and not stopping`) are fine.
- No boolean parameter on a function, method or interface method: pass what the flag was worked out from, a named value, or split the function in two (CA-30). A boolean result or record field is fine.
- Tests are not restricted while a change is written. Once it is finished, at review: delete the tests that only showed something was built or wired, the tests of a fake or a test helper itself, and the tests that a fake and the real adapter agree (CA-31, review only). A test of a decision the product makes stays; so does every tripwire.

@AGENTS.md
```

Before writing it, fill every `<…>`. Delete the hook line if the stop-gate was not installed, the
audit line if the project runs the kit checks as its own arch test, the mechanism line if it has no
mechanism dir, and drop rings the project does not have. An adopter that enforces its placement
manifest in its own test sees `N/A CA-23` from the audit; expected — list it in the audit line.
Keep the file to 40 lines or fewer: it is loaded into every agent turn.

## (c) `ARCHITECTURE.md`

```markdown
# Architecture

Clean Architecture with constructor DI. Dependencies point inward; checks are mechanical and run
in the normal test suite. Features: [docs/product-specs/index.md](docs/product-specs/index.md).
Transitional items and debt: [docs/exec-plans/tech-debt-tracker.md](docs/exec-plans/tech-debt-tracker.md).

## Rings

| Ring | Directory | Holds | May import |
|---|---|---|---|
| utils | `<src>/utils/` | pure generic helpers and generic control flow (`saga`), one category per file | stdlib |
| domain | `<src>/domain/` | entities, value objects and the guards that keep them valid, domain errors | stdlib, utils<, allowed libs> |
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
| `<src>/utils/saga.<ext>` | saga runner: generic control flow, stdlib only (CA-28); copied from the skill's template | `Saga*`, `RetryPolicy` |
| <`<src>/infrastructure/<mechanism>/*.<ext>`> | <tech-agnostic mechanism (declared in `mechanism_dirs`, RP-8); stdlib-only; composed by repositories only> | <the mechanism + its sink Protocol (`WriteBehindBuffer`, `BatchSink`)> |
| <`<src>/infrastructure/repositories/<mechanism>/*.<ext>`> | <adapter composing the mechanism: `<mechanism>_<thing>_repository` + `*_sink` adapting to a consumer-owned store Protocol> | <`<Mechanism><Thing>Repository`, `*Sink`, `*Store`> |
| <…> | <…> | <…> |

No row fits → STOP and ask. Never park a file at a package root and never widen a row.

### Outside the source root

The rings and the manifest cover `<src>/` only (the skill's `rules.md` §Scope). A tool that runs no
use case of the core calls its libraries directly: no port, interactor, provider or placement row.
One row per kind; work that needs a rule the core owns goes in the rings instead.

| Path | Holds | Notes |
|---|---|---|
| `<entry file>` | the app's entry point: load settings once, wire, run | thin: the work is in the rings |
| <`<migrator entry file>`> | <applies the migrations with `<migration library>`, then exits> | <an outsider: calls the library directly> |
| <`migrations/`, `scripts/`, `tools/<name>/`> | <…> | <…> |

Writes that must succeed together: one store with the write set known up front → a port method named for
the write set (CA-27); one store with writes that depend on reads inside the transaction → a
`<Work>UnitOfWork` port; several stores, or a store plus an outside service → a saga interactor on
`SagaRunner` (CA-28), each step one port call, which may itself be an atomic write.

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
| CA-15 composition-root-wires | wire() opens nothing; Container.start() opens; aclose() reverses; feature factories (`bootstrap/factories/`) wire too |
| CA-16 handlers-take-interactors | handlers never import ports |
| CA-17 triggers-outside-use-cases | loops that wait on the clock are triggers in `interfaces/<trigger>/` (`<Thing>Timer`), call inward; a `break` does not exempt |
| <CA-18 queries-outside-code> | <SQL only in `<queries dir>`, compiled by `<generator>`> |
| <CA-19 support-helpers-typechecked> | <`<support dir>` type-checked in the unit suite> |
| CA-20 domain-holds-enterprise-knowledge | domain = entities and value objects with the guards for their own invariants, domain errors, id spellings; pipeline policy lives in `use_cases/<feature>/policies/` |
| CA-21 adapters-take-data-not-policy | providers/repositories import only use-case ports/dto/errors/config; the interactor passes WHAT, the adapter decides HOW |
| CA-22 infrastructure-holds-only-adapters | infrastructure holds only `providers/`, `repositories/`, generated code, declared mechanism dirs and settings; nothing loose at its root; a mechanism is stdlib-only (+ everywhere list), imports nothing first-party but `utils/`, and is composed by repositories only |
| CA-23 placement-manifest | every source file matches one placement row (glob → role → type-name pattern); no `*Driver`/`*Scheduler` types; no dead rows |
| CA-24 sources-are-tracked | no source or build file matched by `.gitignore`; name packages after what they hold (`build_info`, not `build`) |
| CA-25 named-predicates-over-negated-compounds | no `not (...)`/`!(...)` over and/or: a named predicate, never a De Morgan flip |
| CA-26 function-examples | every function and method's doc ends with an example: the call (args + kwargs) and its sample return; pure ones run, impure ones are marked skipped |
| CA-27 atomic-write-sets | one store's write set = one port method; the adapter owns the transaction; no session crosses a port; conflicts → `use_cases/errors`, retried by the interactor |
| CA-28 sagas-span-stores | work across stores/services = a saga on `SagaRunner`: compensatable → pivot → retryable; idempotent keyed steps; pending status; reconciliation when half-done state matters |
| CA-29 one-composition-root-per-app | each app (server, CLI, worker) has its own builder, container, settings record and entry point; shared wiring in `<Feature>Factory` under `bootstrap/factories/`; builders never import each other |
| CA-30 no-flag-arguments | no boolean parameter: pass the fact behind the flag, a named value, or split the function |
| CA-31 no-scaffolding-tests | once a change is finished (never while it is written): no test that only shows something was built or wired, none of a fake or helper itself, none that a fake and the real adapter agree |

Full text, incidents and exemptions: the `clean-arch` skill, `references/rules.md`.

## Running the checks

- Everything: `<test command>`
- Architecture only: `<arch test command>`
- Import contracts: `<import contract command>`
- Docs check: `<docs check command>`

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

## (d) `docs/README.md` — the index

```markdown
# Knowledge base

The system of record for <service>. Entry: [AGENTS.md](../AGENTS.md). Navigate index → folder index
→ doc. The docs check (part of the gate) fails a missing required file, an orphan doc, a broken
relative link, an `AGENTS.md` over 150 lines and a stale generated doc.

| Doc / folder | Holds |
|---|---|
| [ARCHITECTURE.md](../ARCHITECTURE.md) | rings, where new code goes, rules in force, registration points |
| [design-docs/](design-docs/index.md) | durable design decisions; [core beliefs](design-docs/core-beliefs.md) |
| [PLANS.md](PLANS.md) | how exec plans work; active and completed plans |
| [exec-plans/tech-debt-tracker.md](exec-plans/tech-debt-tracker.md) | known debt and transitional items |
| [product-specs/](product-specs/index.md) | features: what they do, where they live |
| [references/](references/index.md) | external reference material |
| [generated/](generated/README.md) | generated docs and how to regenerate them |
| [QUALITY_SCORE.md](QUALITY_SCORE.md) | grade per area, tracked gaps |
| [RELIABILITY.md](RELIABILITY.md) | runtime invariants |
| [SECURITY.md](SECURITY.md) | security model and findings |
| <[legacy/](legacy/index.md)> | <pre-refactor docs, frozen> |

A new doc or folder gets a line here or in its folder index, in the same change.
```

## (e) `docs/design-docs/` — `index.md`, `core-beliefs.md`, one doc per decision

```markdown
# Design docs

One doc per durable design decision. Status: current · superseded (link the successor; keep the
old doc) · draft. Last verified: the date someone checked the doc against the code (doc-gardening
updates it).

| Doc | Decision (one line) | Status | Last verified |
|---|---|---|---|
| [core-beliefs.md](core-beliefs.md) | agent-first operating principles | current | <YYYY-MM-DD> |
| <[<decision>.md](<decision>.md)> | <…> | <…> | <…> |

Shape of a design doc: Status + last verified · Context (the forces when decided) · Decision
(stated so it can be checked) · Consequences (cost, what it rules out, which check enforces it) ·
Links (code paths, the ARCHITECTURE.md row, the plan that introduced it).
```

```markdown
# Core beliefs

Agent-first operating principles for <service>. One line each plus why. Changing one is a design
decision: record it in [index.md](index.md).

1. **The repository is the system of record.** What is not in the repo does not exist for an agent: decisions, plans and findings land in `docs/`, not in chat or tickets.
2. **A map, not a manual.** [AGENTS.md](../../AGENTS.md) points; the docs hold the detail; an agent reads what its task needs.
3. **Mechanical over conventional.** A rule that matters has a check; a firing check is a stop, never a narrowing.
4. **Behaviour changes are explicit.** A refactor freezes behaviour; a deviation is numbered in its plan.
5. **One fact, one home.** Link, don't copy.
6. **Plans are versioned artifacts** with progress and a decision log ([PLANS.md](../PLANS.md)).
7. **Verify, then relay.** A report (an agent's or a person's) is checked against the evidence before it drives a decision.
8. <project-specific belief.>
```

## (f) `docs/PLANS.md` and an exec-plan folder

```markdown
# Plans

How multi-step work is planned, tracked and closed. A plan is a versioned folder, not a chat thread.

## Lifecycle

1. Work spanning more than one commit or session gets `exec-plans/active/<plan>/` (kebab-case slug), listed under Active.
2. Every step updates the plan's `STATUS.md` (progress + decision log) in the step's own commit.
3. Done: `git mv exec-plans/active/<plan> exec-plans/completed/<plan>`, move its row to Completed, and index what remains (debt, transitional items) in [tech-debt-tracker.md](exec-plans/tech-debt-tracker.md) — links into the plan, not copies.

## Plan folder

| File | Holds |
|---|---|
| `plan.md` | goal, scope, non-goals, invariants, steps with done-when, numbered deviations (D1, D2…), risks; links STATUS.md and LESSONS.md |
| `STATUS.md` | current gate, progress ledger (step/packet → state → commit, each brief linked), decision log, open items |
| `packets/<id>.md` | one brief per delegated packet, plus the common-rules file every brief links |
| `LESSONS.md` | process lessons, updated at each milestone |

## Active

| Plan | Goal | Started | Status |
|---|---|---|---|
| <[<plan>](exec-plans/active/<plan>/plan.md)> | <…> | <YYYY-MM-DD> | <step n of m> |

## Completed

| Plan | Goal | Completed |
|---|---|---|
```

Inside the plan folder (relative links survive the move to `completed/`: same depth):

```markdown
# <Plan title>

Goal: <one sentence>. Progress and decisions: [STATUS.md](STATUS.md). Lessons: [LESSONS.md](LESSONS.md).

## Scope and non-goals
## Invariants            (refactor: the step-0 list, each with the characterization test that pins it)
## Steps                 (each with done-when; packets per step)
## Deviations            (D1, D2…: what changes, where it shows, who approved)
## Risks
```

```markdown
# <Plan title> — status

Plan: [plan.md](plan.md).

## Current gate
## Progress
| Step / packet | Brief | State | Commit |
|---|---|---|---|
| <id> | [<id>](packets/<id>.md) | <merged / in review / blocked> | `<sha>` |
## Decision log
| Date | Decision | Why | Where it shows |
|---|---|---|---|
## Open items
<blocked work; questions for the user. Security findings go to [SECURITY.md](../../../SECURITY.md); transitional items are indexed in [tech-debt-tracker.md](../../tech-debt-tracker.md).>
```

```markdown
# <Plan title> — lessons

What we would do the same way again, and what went wrong and why. Updated at each milestone.
Lessons that hold beyond this plan also go to [core-beliefs.md](../../../design-docs/core-beliefs.md).

## <Area>
- **<Lesson.>** <What happened; what we do now.>
```

## (g) `docs/exec-plans/tech-debt-tracker.md`

```markdown
# Tech-debt tracker

Index of known debt and transitional items. One row per item; the detail lives where it was decided
(a plan section, a design doc) and is linked, not copied. Delete the row in the commit that removes
the item.

| Id | Item | Code | Removed by (step / trigger) | Owner | Detail |
|---|---|---|---|---|---|
| TD-<n> | <what is temporary or wrong> | `<path>` | <plan step, or "when <condition>"> | <name> | <[<doc>](<link>)> |
```

## (h) `docs/generated/README.md`

```markdown
# Generated docs

Machine-generated: never edit by hand. Each file here is declared in the docs check's `generators`
(the doc + a command that prints it); the docs check fails a stale or undeclared file.

| Doc | Generated from | Regenerate |
|---|---|---|
| <[<name>.md](<name>.md)> | <source> | `<command> > docs/generated/<name>.md` |
```

## (i) `docs/product-specs/index.md`

```markdown
# Product specs

What the service does, feature by feature. One row per feature (a `<src>/use_cases/<feature>/`
folder); a spec doc only when the row is not enough.

| Feature | What it does (one line) | Code | Entry points | Spec |
|---|---|---|---|---|
| <feature> | <…> | `<src>/use_cases/<feature>/` | <routes / triggers / consumers> | <[<feature>.md](<feature>.md)> |

Shape of a spec doc: purpose, actors, flows (happy + failure), invariants, entry points, data owned,
open questions.
```

## (j) `docs/references/index.md`

```markdown
# References

External reference material for agents: library and API docs pinned to the versions this repo uses
(llms.txt-style excerpts), so an agent reads them here instead of guessing. One file per source.

| Reference | Source (URL, version) | Why we need it | Fetched |
|---|---|---|---|
| <[<library>-llms.txt](<library>-llms.txt)> | <url @ version> | <…> | <YYYY-MM-DD> |
```

## (k) `docs/QUALITY_SCORE.md`

```markdown
# Quality score

Grade per area (feature or ring) and the gaps being tracked. Updated at the end of each plan and by
doc-gardening. **A** tested + tripwired + documented · **B** tested; docs or tripwires lag ·
**C** thin tests · **D** known broken.

| Area | Grade | Tests | Tripwires | Docs | Gaps | Reviewed |
|---|---|---|---|---|---|---|
| <feature or ring> | <A–D> | <unit / functional / none> | <arch checks, guards> | <spec?> | <tracker / plan link> | <YYYY-MM-DD> |
```

## (l) `docs/RELIABILITY.md`

```markdown
# Reliability

Runtime and operational invariants: what must stay true in production, and what enforces each. An
invariant with no enforcement is a gap in [QUALITY_SCORE.md](QUALITY_SCORE.md).

## Runtimes

| Entry point | Runs as | Lifecycle |
|---|---|---|
| `<entry file>` | <process / function / worker> | `wire()` builds, `Container` start opens, close reverses (CA-15) |

## Invariants

| Invariant | Why | Enforced by |
|---|---|---|
| Boot is two-phase: wiring opens nothing; start opens in order; close reverses | a half-built graph leaks connections | CA-15, CA-14 |
| Fail loud at boot; no degraded mode | a missing dependency must not surface in production | CA-10 |
| <Every outbound call has a timeout> | <…> | <test / review> |
| <Every I/O is awaited; no fire-and-forget> | <…> | <…> |
| <Queue jobs are idempotent> | <…> | <…> |

## Atomic write sets (CA-27)

| Port method | Store | Writes together | On conflict |
|---|---|---|---|
| <`<Port>.<writeSet>`> | <store> | <records written in one transaction> | <use-case error; retries in `<Interactor>`> |

## Sagas (CA-28)

| Interactor | Steps (compensatable → **pivot** → retryable) | Saga id from | Pending status | Reconciliation |
|---|---|---|---|---|
| <`<VerbObject>`> | <step → **pivot step** → step> | <event id / idempotency key> | <field and values, or none> | <`<Work>ReconcileTimer`, or none and why> |

## Failure modes

| Failure | Effect | Detection | Response |
|---|---|---|---|
```

## (m) `docs/SECURITY.md`

```markdown
# Security

## Model

- Trust boundaries: <who calls the service; what is authenticated where>.
- AuthN / AuthZ: <mechanism; where it is enforced; the permission model>.
- Secrets: <source>; read only in providers/bootstrap (CA-08).
- Sensitive data: <what is held, where, retention>.

## Findings

Known defects, carried over or found later. A refactor freezes behaviour, so it RECORDS a finding
here (route or file, the missing check, the evidence) and never fixes it in a refactor commit; the
fix is a separate, user-approved change that updates the row.

| Id | Found (date, by) | Where | Missing check / defect | Evidence | Severity | Status |
|---|---|---|---|---|---|---|
| SEC-<n> | <YYYY-MM-DD, plan / packet> | <route or path> | <…> | <file:line, test> | <high / med / low> | <open / fixed in `<sha>` / accepted by <name>> |
```

## (n) `docs/legacy/index.md` (refactor only)

```markdown
# Legacy docs (frozen)

Docs that predate the <plan> refactor ([PLANS.md](../PLANS.md)), moved here unedited (`git mv`,
history kept). Frozen: not maintained, possibly wrong; the code and the docs outside this folder
win. Exempt from the docs check's link check; this index is checked and lists every file here.
A superseded row links its successor; the folder goes when every row is superseded (tracked in
[tech-debt-tracker.md](../exec-plans/tech-debt-tracker.md)).

| Doc | Was at | Topic | Superseded by |
|---|---|---|---|
| [<NAME>.md](<NAME>.md) | `<old path>` | <one line> | <[<doc>](<link>) / —> |
```

## Doc-gardening

A periodic, manual pass that finds docs which no longer match the code, fixes the docs only, and
reports what it changed and what it could not fix. Prompt: this skill's
`templates/commands/doc-gardening.md`; copy it to `.claude/commands/doc-gardening.md` (Claude Code:
`/doc-gardening [scope]`; other agents run the same file as a prompt) and fill its `<docs check
command>`. The cadence lives in `AGENTS.md`.
