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
| use_cases | `<src>/use_cases/` | interactors; `ports/` (interfaces + records); `dto/`; `config`; `errors` | domain, utils |
| interfaces | `<src>/interfaces/` | handlers, guards, error mappers; `<trigger>/` (e.g. `scheduling/`): timers / queue consumers calling inward | use_cases (not ports), domain, utils, <web framework> |
| infrastructure | `<src>/infrastructure/` | `providers/`, `repositories/`, `<generated>/`, the settings module — nothing else | use_cases, domain, utils; SDKs in providers only |
| bootstrap | `<src>/bootstrap/` | `wire()`, `Container` (start/aclose), `Server` | everything |
| main | `<entry file>` | load settings once, run Server | bootstrap |

Ports live in `<src>/use_cases/ports/`. Null Objects live beside their port.

## Rules in force

| Id | Rule (one line) |
|---|---|
| CA-01 dependency-rule | imports point inward; interfaces ⟂ infrastructure |
| CA-02 framework-free-core | domain/use_cases import stdlib + project + allow-list only |
| CA-03 utils-at-the-bottom | utils is stdlib-only, imports no ring |
| CA-04 ports-owned-inward | use cases reach out only via ports; ports own crossing records; DTOs to handlers |
| CA-05 constructor-injection | collaborators arrive via constructor; never constructed inside |
| CA-06 no-free-functions | free functions only: utils helpers, constructors, entry point |
| CA-07 providers-and-repositories | providers open services + read settings; repositories implement ports over them |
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
| CA-20 domain-holds-enterprise-knowledge | domain = entities, value objects, id spellings; pipeline policy lives in `use_cases/<feature>/` |
| CA-21 adapters-take-data-not-policy | providers/repositories import only use-case ports/dto/errors/config; the interactor passes WHAT, the adapter decides HOW |
| CA-22 infrastructure-holds-only-adapters | infrastructure holds only `providers/`, `repositories/`, generated code and settings; nothing loose at its root |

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

## Tolerated exceptions

| Rule | Path[:symbol] | Reason | Owner |
|---|---|---|---|
| <CA-05> | <path:_PerCallState> | <private per-call state, built per invocation> | <name> |

## Enforcement decisions

| Date | Choice (pre-commit / CI / both / tests only) | Files written | Uninstall |
|---|---|---|---|
| <YYYY-MM-DD> | <choice> | <files> | <command> |
```

## (b) Section for the project's `CLAUDE.md` / `AGENTS.md` (≤20 lines)

Append; do not rewrite existing content.

```markdown
## Architecture

- Layout, rules and registration points: `docs/architecture.md`. Rule ids `CA-xx` come from the `clean-arch` skill.
- Before every commit run `<arch test command>` (also part of `<test command>`).
- Dependencies point inward: utils ← domain ← use_cases ← interfaces | infrastructure ← bootstrap ← main.
- Ports (interfaces + the records crossing them) live in `<src>/use_cases/ports/`; Null Objects beside them.
- Collaborators arrive through constructors; `wire()` in `<src>/bootstrap/` builds the graph and opens nothing.
- Settings and SDK imports live only in `<src>/infrastructure/providers/`.
- Handlers take use cases, never ports. Timers/queue consumers are triggers in `<src>/interfaces/<trigger>/`; infrastructure holds only providers, repositories, generated code, settings.
- New component in an existing ring: no config needed. New ring, new third-party lib in a restricted ring, or a tolerated exception: see "Registration points" in `docs/architecture.md`.
```
