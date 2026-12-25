# TypeScript

What `SKILL.md` Step 0 promises for this language. Rule text and severities stay in
`references/rules.md`; this file only supplies the TypeScript-specific mechanics.

## Ring directories

Root is `src/` (ESM, `"type": "module"`). Filenames are kebab-case.

| Ring | Directory | Notes |
|---|---|---|
| utils | `src/utils/` | no project imports, one category per file |
| domain | `src/domain/entities/`, `src/domain/identity/`, `src/domain/errors/` | what stays true without this service, with the guards that keep it valid (CA-20); no `rules/` grab-bag |
| use-cases | `src/use-cases/<feature>/`, `src/use-cases/ports/`, `src/use-cases/dto/` | `<feature>/*.ts` holds interactors only (verb-first `<Verb><Object>`, e.g. `CreateGreeting`); `<feature>/policies/*.ts` holds the pure policies they compose (no IO, role-noun names, e.g. `GreetingRenderer`); cross-cutting interactors at the root; ports own the records crossing them |
| interfaces | `src/interfaces/http/handlers/` (or `cli/`, `grpc/`…) | sibling of infrastructure |
| infrastructure | `src/infrastructure/providers/`, `src/infrastructure/repositories/` | sibling of interfaces |
| bootstrap | `src/bootstrap/` | `wire()` + `Container` + `Server` |
| main | `src/main.ts` | entry point; the one free-function exemption besides `utils/` |

Outside the rings (`references/rules.md` §Scope): the checks scan `srcRoot` (`src/`) only. A tool
that runs no use case of the core — a migration runner (`migrations/`), a generator or a one-off
script under `scripts/` — is an outsider: it imports the libraries it needs directly and gets no
port, provider, builder or placement row.

Ring classification (`Ctx.ringOfPath`) reads only the FIRST path segment under `srcRoot` and
matches it against `Config.archRings[ring].path`'s own first segment — a feature folder nested
arbitrarily deep under `use-cases/` (`use-cases/greetings/create-greeting.ts`,
`use-cases/greetings/policies/greeting-renderer.ts`) is already `"use-cases"` by this rule, with
no glob to widen. `selftest/typescript/fixtures/ca06_nested_use_case_folder` proves a violation two
levels deep under a ring directory is still scanned (§Checks CA-06); `ca21_adapter_imports_nested_policy`
proves the same for a `policies/` module three levels deep (§CA-21).

## Idiom mapping

| Concept | TypeScript spelling |
|---|---|
| Port (interface) | a plain `interface` in `use-cases/ports/<name>.ts` — TS interfaces are structurally checked, no `@runtime_checkable` equivalent needed |
| Named immutable record | a `readonly` `interface`/`type` beside the port/DTO it belongs to — **not** a class. Chosen over "class with readonly fields" because TS interfaces are pure compile-time shape with zero runtime cost or CA-05 question to ask; a class would need either a constructor (ceremony for a value with no behaviour) or to dodge CA-05 by holding zero fields, which is more surprising than "records are never classes." |
| Entity behaviour (CA-20) | the record stays a `readonly` interface; a rule true of that data is a class in the SAME `domain/entities/<entity>.ts` module: a value object that checks its invariant in its constructor (`new AnswerKey(type, answers).isUnpassable()`), or a stateless rule class over the record (`class VersionRetirement { isRetired(v: CourseVersion): boolean; assertOpen(v: CourseVersion): void }`). A class, never a free function (CA-06); never a `use-cases/*/policies/` class other features import |
| Domain error (CA-20) | `src/domain/errors/<name>-error.ts`: `class VersionRetiredError extends DomainError` (base in `domain/errors/domain-error.ts`, `extends Error`), no HTTP status or code; the handler maps it to the transport (`409`) |
| Null Object | a class implementing the port, declared in the SAME module as the port, returning the EMPTY value from every method. Needs no constructor (zero fields) unless it has genuine tunables. |
| Lifecycle pair | `open(): Promise<void>` / `close(): Promise<void>` on every provider (an `interface Lifecycle { open(); close(); }` in `bootstrap/container.ts`); a no-op `open()` if the client is lazy |
| Settings | a class whose constructor parses `process.env` once through a `zod` schema into `readonly` fields (`new Env()`), read ONLY in `infrastructure/` (top level, not inside `providers/`/`repositories/` specifically), `bootstrap/`, and `main.ts`. A bare `loadEnv()` FUNCTION is not used — it would be a free function outside `utils/`, i.e. a CA-06 violation; wrapping the same parse in a constructor sidesteps that for free. |
| Handler / controller | a plain class taking interactors through its constructor, exposing `register(app: FastifyInstance): void` (or the framework's route-registration shape) |
| Composition root | `class ContainerBuilder { wire(): Container }` (a plain, non-`async` method, no I/O) + `class Container { start(): Promise<void>; close(): Promise<void>; }` (async, owns the lifecycle) |
| Atomic write set / unit of work (CA-27) | a port method named for the business write set (`trackCourseContent(request)`) whose adapter opens, commits and aborts the transaction; a read-dependent write set is a `{Work}UnitOfWork` port, `run<T>(work: (stores: {Work}Stores) => Promise<T>): Promise<T>`, the stores bound to the session by the adapter. No driver session type in any port signature: `import type` of a driver counts for CA-02. A store conflict rejects as an error class in `use-cases/errors/` |
| Saga runner (CA-28) | `src/utils/saga.ts` (shipped by the template, with `tests/unit/utils/saga.test.ts`): `new SagaRunner(compensationRetry)` built in `wire()`, injected into the saga interactor; `run(saga, steps): Promise<SagaOutcome>`. `SagaStep` is a union on `kind` (`compensatable` requires `compensation`, `retryable` requires `retry`), so the compiler rejects a compensatable step without its undo; order is checked at run time before step 1. Actions and compensations are `() => Promise<void>` closures over ids and keys computed before the run; a compensation never closes over the request's `AbortSignal` |
| Entry point | `src/main.ts`, one `export function main(): void`, called with a bare `main();` at module scope (no `if (require.main === module)` — that guard is CommonJS; ESM has no equivalent worth adding for a template) |

## Registration points (RP-1…RP-8) — where they live in this repo

RP-1…RP-6 and RP-8 live in ONE place: the object returned by `defaultConfig()` at the top of
`tests/architecture/arch-checks.ts`.

| Id | Config field(s) |
|---|---|
| RP-1 | `srcRoot`, `archRings` |
| RP-2 | `thirdpartyAllow` (per ring: `{module, reason, owner}[]`) + `thirdpartyAllowEverywhere` (every ring incl. utils; default `zod`; criteria in `references/enforcement-and-hooks.md`) |
| RP-3 | `archExceptions` (`{rule, path, reason, owner}[]`) |
| RP-4 | `baselineFile` |
| RP-5 | `wiringModule` |
| RP-6 | `generatedDirs` |
| RP-7 | `PROJECT_PLACEMENTS` via `projectConfig()` (CA-23; kit default `placements: []` = not adopted) |
| RP-8 | `mechanismDirs` (CA-22 mechanism dir; edit the list. Forgotten → CA-22 loose module; stale → "matches no source file"; invalid entry → CA-22 config finding at line 0) |

CA-23's `bannedTypeSuffixes` lives in the same block; `placements` defaults to `[]` there and the
project's rows live next to it in `PROJECT_PLACEMENTS` (see §CA-23 in TypeScript form).

A project whose layout differs from the template does not edit `arch-checks.ts` — it passes
`--config path/to/overrides.json` with the same key names, or copies `arch-checks.ts` in and
edits the `defaultConfig()` block directly (the template ships the direct-edit form, same as the
Python kit, since a project owns its copy after `init`).

## Everywhere-allowed libraries (RP-2 global)

`Ctx.allowedThirdparty(ring)` is the ONE helper every third-party check (`checkCA02`, `checkCA03`,
`checkCA07`) reads from: it returns `thirdpartyAllow[ring] ∪ thirdpartyAllowEverywhere` as a
`Set<string>` of top-level package names. `checkCA03` (utils) calls it with `ring = "utils"` —
that per-ring key stays empty by default, so in practice utils ends up "stdlib + the everywhere
list only," same as the Python kit. Because the config is a plain object merged with `{...cfg,
...overrides}` in `main()`, a `--config` JSON that replaces `thirdpartyAllow` wholesale (and says
nothing about `thirdpartyAllowEverywhere`) keeps the default `zod` entry in force.

Package-name matching is the SAME `topLevelPackage()` used everywhere else in this file: a scoped
package (`@scope/pkg`) matches on its first two path segments, and a subpath import (`zod/v4`)
matches on its first segment (`zod`) — no separate matching logic was needed for the everywhere
list. Criteria for what belongs on this list: `references/enforcement-and-hooks.md`
§Everywhere-allowed libraries.

## §Checks

| Rule | Check function (`arch-checks.ts`) | Command |
|---|---|---|
| CA-01 dependency-rule | `checkCA01` | `npx vitest run tests/architecture -t CA-01` |
| CA-02 framework-free-core | `checkCA02` — type-only imports (`import type`, `export type … from`) count: a driver type in a port couples the core with no runtime edge (CA-27) | `npx vitest run tests/architecture -t CA-02` |
| CA-03 utils-at-the-bottom | `checkCA03` | `npx vitest run tests/architecture -t CA-03` |
| CA-04 ports-owned-inward | `checkCA04` (mechanical subset only; port-as-parameter-type + DTO mapping stay review) | `npx vitest run tests/architecture -t CA-04` |
| CA-05 constructor-injection | `checkCA05` (scans `ClassDeclaration`s only — see TS form below; "constructs no collaborator" stays review) | `npx vitest run tests/architecture -t CA-05` |
| CA-06 no-free-functions | `checkCA06` (TS form below) | `npx vitest run tests/architecture -t CA-06` |
| CA-07 providers-and-repositories | `checkCA07` — plus: a file under `<repositoriesDir>/<a>/` importing a module under `<repositoriesDir>/<b>/` (b≠a, type-only imports included) fails ("repository `<a>` imports sibling repository `<b>`"); files at the repositories root belong to no store, so importing one or from one is not a sibling edge | `npx vitest run tests/architecture -t CA-07` |
| CA-08 config-as-values | `checkCA08` | `npx vitest run tests/architecture -t CA-08` |
| CA-09 no-service-locator | `checkCA09` (grep patterns + an AST pass for a top-level mutable `let`/`var`) | `npx vitest run tests/architecture -t CA-09` |
| CA-10 fail-loud-boot | `checkCA10` (TS spelling below) | `npx vitest run tests/architecture -t CA-10` |
| CA-11 named-port-shapes | `checkCA11` | `npx vitest run tests/architecture -t CA-11` |
| CA-12 read-ports-directly | `checkCA12` (heuristic, no type checker — see Limits below) | `npx vitest run tests/architecture -t CA-12` |
| CA-13 null-object-not-null | `checkCA13` (TS form below) | `npx vitest run tests/architecture -t CA-13` |
| CA-14 probe-through-ports | `checkCA14` | `npx vitest run tests/architecture -t CA-14` |
| CA-15 composition-root-wires | `checkCA15` | `npx vitest run tests/architecture -t CA-15` |
| CA-16 handlers-take-interactors | `checkCA16` | `npx vitest run tests/architecture -t CA-16` |
| CA-17 triggers-outside-use-cases | `checkCA17` (TS form below) | `npx vitest run tests/architecture -t CA-17` |
| CA-18 queries-outside-code (recommended) | `checkCA18` — returns `null` (n/a, never FAIL) unless `Config.queriesDir` is set. It judges only the folders that can run SQL: every file of a folder in which some file imports a library that runs SQL text (`Config.sqlDriverImports`, package names matched on a path segment; default `pg`, `pg-pool`, `postgres`, `mysql`, `mysql2`, `better-sqlite3`, `sqlite3`, `node:sqlite`, `knex`, `kysely`, `drizzle-orm`, `typeorm`, `sequelize`, `@prisma/client`) or a file under `Config.generatedDirs`, type-only imports included. A project's `sqlDriverImports` replaces the list. Not seen: a statement kept in a package that imports neither and handed to another package's method that takes SQL text (such a method is a review finding) | `npx vitest run tests/architecture -t CA-18` |
| CA-19 support-helpers-typechecked (recommended) | not a separate check — `tsconfig.json` includes `tests/`, so `npm run typecheck` (`tsc --noEmit`) already fails on a support helper's signature drift. The compiler covers it, per `rules.md`'s own note for Go/TS. | `npm run typecheck` |
| CA-20 domain-holds-enterprise-knowledge | review, both directions — (1) list domain classes with their consumers: a class consumed by one feature only is a finding; (2) list `use-cases/*/policies/` classes imported by three or more features whose inputs are domain types only: a candidate entity rule (no check function, no cheap mechanical proof) | — |
| CA-21 adapters-take-data-not-policy | `checkCA21` (TS form below) | `npx vitest run tests/architecture -t CA-21` |
| CA-22 infrastructure-holds-only-adapters | `checkCA22` (TS form below) | `npx vitest run tests/architecture -t CA-22` |
| CA-23 placement-manifest | `checkCA23` (TS form below) — returns `null` (n/a, never FAIL) when `Config.placements` is empty | `npx vitest run tests/architecture -t CA-23` |
| CA-24 sources-are-tracked (recommended, S4) | `checkCA24` — one `git check-ignore --stdin -v` over every hand-written `src/` file plus the build files present at the root (`package.json`, `package-lock.json`/`pnpm-lock.yaml`/`yarn.lock`, `tsconfig*.json`, `Dockerfile`); exit 0 → one finding per ignored path naming `<source>:<line>:<pattern>` (a `!pattern` re-include is skipped), 1 → none, other → one `.gitignore` finding "git check-ignore failed (exit <n>): <stderr>". Returns `null` (n/a) when git is missing or the root is not inside a work tree. Checks untracked files only (git never reports a tracked file as ignored) | `npx vitest run tests/architecture -t CA-24` |
| CA-25 named-predicates-over-negated-compounds (S4) | `checkCA25` — a `PrefixUnaryExpression` (`!`) whose operand, parens stripped, is a `&&`/`\|\|` `BinaryExpression`. The De Morgan form `!a \|\| !b` and simple mixes (`n < m && !s`) are review-only. On by default; `Config.negatedCompoundCheck: false` returns `null` (n/a) | `npx vitest run tests/architecture -t CA-25` |
| CA-26 function-examples (recommended, S4) | review-only — inspect by reading; no checker yet. Idiom: each function's/method's TSDoc/JSDoc comment ends with an `@example` block showing the call with its arguments (an options object spelled out) and the value it returns (`// => …`); a `void` function shows no return; interface method signatures included (the example documents the contract) | — |
| CA-27 atomic-write-sets | review — no check function. CA-02 catches the loudest symptom (a driver session type imported into a port, `import type` included) | — |
| CA-28 sagas-span-stores | review — no check function. The runner's own shape check rejects a misordered saga before any step runs; the template's `saga.test.ts` covers the runner | — |
| CA-29 one-composition-root-per-app (S1) | review + behaviour tests — no check function yet. Review: `npx madge --ts-config tsconfig.json src/main-<app>.ts` lists the entry point's import closure; another app's builder, container or boot module in it fails. Project import contract once a second app exists: `src/bootstrap/*-container-builder.ts` imports no other `*-container-builder`. Tests: `references/multiple-apps.md` step 8; the real-process one spawns `node --import tsx src/main-<app>.ts` (or the built file) with `cwd` a temp dir | the project's own tests |
| CA-30 no-flag-arguments (recommended, S4) | `checkCA30` — the parameters of every function declaration, method, constructor (parameter properties included), method signature of an interface or a type literal, and of a function expression or arrow function that initialises a variable or a class property. One finding per boolean parameter, at the line of the function's name (the constructor's line), what "`<function>` takes the boolean parameter `<name>`" (`Class.method`, `Class.constructor`, `Interface.method`). A parameter is boolean when its type is `boolean`, alone or in a union with only `undefined`/`null`, optional (`x?: boolean`) included, or its initializer is the literal `true`/`false`. Not flagged: `set` accessors, a function-typed parameter or property, `boolean[]` (a rest parameter included), `boolean \| string`, and anything inside a function body or passed inline as an argument (a closure or a callback is never entered). On by default; `Config.flagArgumentCheck: false` returns `null` (n/a) | `npx vitest run tests/architecture -t CA-30` |
| CA-31 no-scaffolding-tests (recommended, S4) | review-only — a pass over the tests once a change is finished, never while it is written: a test that only shows something was built, wired or passed along, a test of a test double or helper itself, and a test that a fake and the real adapter agree are deleted with what they leave unused. No checker: whether a test guards a decision is a judgement | — |

Everything else in `rules.md` for each rule (the "why", the smell, the full fix) is prose; the
table above is the mechanical half only.

## The one dependency: `typescript`, and how it is resolved

`arch-checks.ts` uses the TypeScript **compiler API** (`ts.createSourceFile`, `ts.SyntaxKind`,
`ts.forEachChild`…) for every AST question — no `import-linter`/`madge`/eslint-plugin equivalent,
no bundler, no `ts-node`. It never statically `import`s `"typescript"`; `loadTypeScript(root)`
resolves it at runtime with `createRequire(path.join(root, "package.json")).resolve("typescript")`
and a dynamic `import()` of the resolved path — target repo's own dependency first. If that fails
(the repo has no `typescript` installed, or the audit script itself is invoked from OUTSIDE any
project), it falls back to the skill's own copy at `selftest/typescript/node_modules` (resolved
relative to `arch-checks.ts`'s own file location, four directories up to the skill root then into
`selftest/typescript`).

**Supported versions: `typescript` `^5.9` or `>=7.1` (the template and the skill's fallback pin
`7.1.0-beta`).** TypeScript 7 (the Go-based rewrite) restructured the npm package: its main entry
(`import "typescript"`) is a `version.cjs` stub with none of `createSourceFile`/`SyntaxKind`, the
AST lives at `typescript/ast`, and parsing goes through the `typescript/sync` API client, which
spawns a tsgo child process. `loadTypeScript` uses the classic module when it has
`createSourceFile`/`SyntaxKind`; otherwise `loadTypeScript7` builds the same shape from
`typescript/ast` + `typescript/sync`, shimming the few classic members 7 dropped or renamed
(`createSourceFile`, `forEachChild` → the `node.forEachChild` method, `isImportCall`,
`isStringLiteralLike`, `isMethodSignature`/`isPropertySignature` → `…Declaration`). Every check
runs unchanged on either. TypeScript 7.0.x is NOT supported: it ships the same API only under
`typescript/unstable/*`, and `loadTypeScript` fails loudly naming both supported ranges.

`arch-checks.ts` is typed against `typescript/ast`, so `npm run typecheck` needs TypeScript ≥ 7.1.
A project that stays on 5.x for its own build can still RUN the checker (the runtime accepts both),
but should exclude `tests/architecture/arch-checks.ts` from its `tsconfig.json` `include`.

## Running the checks

- Everything: `npm test` (also runs the architecture suite)
- Architecture only: `npx vitest run tests/architecture`
- Type-check (also covers CA-19): `npm run typecheck`
- Standalone, no vitest, audits ANY repo: `node tests/architecture/arch-checks.ts --root <repo>`

## Import resolution (relative paths + `paths` aliases)

Every check works off `ImportEdge`s collected per file: `import ... from '...'`, `export ... from
'...'` (re-exports), `import x = require('...')`, and `require('...')`/dynamic `import('...')`
calls. `import type { X } from '...'` (and `export type { X } from ...`) is excluded from every
layer check except CA-02 (a third-party type in `domain`/`use-cases` is a coupling even when
erased) — the whole-import flag only (`importClause.phaseModifier === SyntaxKind.TypeKeyword`;
the older `ImportClause.isTypeOnly` is deprecated), and `import type x = require('...')` likewise; a MIXED import (`import { type A, b } from
'...'`) is treated as a runtime edge, matching how the Python kit only excludes a whole
`TYPE_CHECKING` block, not a per-name flag.

A relative specifier (`./x`, `../x`) resolves against the importing file's directory, trying
`<path>`, `<path>.ts`, `<path>.tsx`, `<path-with-.js-swapped-for-.ts>`, and `<path>/index.ts` in
that order. A `paths`-aliased specifier (`@/*`-style: `Config.tsconfigPath`, default
`tsconfig.json`, read for `compilerOptions.baseUrl`/`paths`, first target only, single wildcard
form) resolves the same way against the alias's target directory. Anything that resolves to a
file OUTSIDE `srcRoot` is tagged `"__outside_src__"` (treated as project-adjacent, not
third-party, so it neither triggers CA-02/07's allow-list nor CA-01's ring check). Anything that
does not resolve at all is treated as external (a Node builtin or an npm package) — `isBuiltin`
checks `node:module`'s `builtinModules`.

## CA-05 in TypeScript form

Only `ClassDeclaration`s are scanned — a named immutable record is a `readonly` interface/type
(§Idiom mapping), so it never reaches this check at all. A class needs a constructor UNLESS it
holds no per-instance state: zero `PropertyDeclaration` members that are not `static` (a `static
readonly` constant beside a Null Object's methods does not by itself require a constructor), or it
`extends` something named/ending in `Error` (a custom domain error). "Constructs no collaborator
itself" (the other half of CA-05) stays review-only, same as Python — the smell-scan mode
approximates it heuristically (any `new UpperCaseName(...)` inside a constructor body).

## R3/CA-06 in TypeScript form

A top-level (module-scope) `function` declaration OR a top-level `const x = (...) => ...` /
`const x = function (...) {...}` is legal ONLY in `src/utils/*.ts`, as `main()` in `src/main.ts`,
and inside `Config.generatedDirs`. An **exported `const` of a non-function VALUE** (a constant, a
zod schema, a config object) is always fine — only function-SHAPED top-level bindings are in
scope, mirroring "a free function that does I/O or holds state," not "any top-level declaration."

## CA-09 TypeScript spellings

`fastify.decorate(`, `app.locals`, `request.server.<x>`, `globalThis.<x> =`/`global.<x> =`
(assignment to a global singleton), `Container.get(`, `ServiceLocator` — grepped, zero allow-list
(`Config.serviceLocatorPatterns`). Plus one AST pass: a top-level `let`/`var` (not `const`) is
flagged as module-level mutable state — the TS shape of the module-global cache/singleton the
constructor-DI rule exists to ban (a `const` binding to an object with mutable fields, e.g. `const
cache = new Map()`, is NOT flagged — only rebindable top-level bindings are, matching "the
variable itself can point somewhere else," not "the thing it points to has mutable innards").

## CA-10 TypeScript spelling

`try { require(...) }` or `try { await import(...) }` guarded by a `catch` clause — a
`TryStatement` whose try-block contains a `require(...)` call or a dynamic `import(...)` call,
and which has a `catch`. `ts.isImportCall` exists at runtime but is not part of the public
`typescript.d.ts` surface, so dynamic-import detection is hand-rolled: a `CallExpression` whose
`.expression` is the `import` keyword token (`ts.SyntaxKind.ImportKeyword`).

## CA-12 in TypeScript form — and its limits

Two structural shapes, no `ts.TypeChecker` involved (a full type-checked `ts.Program` would need
resolving the whole project graph, defeating the "single dependency, no build step" design):

- `(x as any).prop ?? default` — a cast-and-hedge read. Matched even through parentheses
  (`(expr as any)` always parses as a `ParenthesizedExpression` wrapping the `AsExpression` — an
  early version of this check missed that and produced zero findings on real code until fixed).
- `'literal' in x ? a : b` — a reflective membership probe with a literal key — but **only when
  `x` is a MEMBER ACCESS** (`this.port`, `someCollaborator.thing`), never a bare identifier.
  Auditing `chat-service` surfaced the false-positive shape this guard exists for:
  `'flag' in input ? (input.flag ?? null) : (existing?.flag ?? null)` in
  `src/db/annotations-store.ts` — idiomatic TS for "was this optional key supplied on a partial-
  update DTO," with no collaborator and no owned contract anywhere nearby. Restricting the right-
  hand side to a property/element access keeps the check aimed at "reading a THING YOU DEPEND ON"
  rather than "reading a plain function parameter," at the cost of also missing a genuine
  violation shaped `'model_name' in embedder ? ... : ...` where `embedder` is itself a bare local
  variable holding the collaborator (not a field). That residual miss is accepted; a
  TypeChecker-based version could resolve it by checking whether the identifier's declared type is
  a port interface, which is exactly the added machinery this design avoids.
- **Not implemented at all**: optional-chaining-with-fallback on a port-typed collaborator
  (`this.port?.prop ?? default`). Telling "the field is a port I own" from "the field is any
  ordinary optional value" needs type information; without a `TypeChecker` every optional-chain-
  then-`??` in the codebase would have to be flagged, which is not a usable signal (it is one of
  the single most common TS idioms for "use a default"). Left as a documented gap rather than a
  noisy heuristic.

## CA-13 in TypeScript form

`param?: T` (an optional constructor parameter) OR a constructor parameter typed `T | undefined`
/ `T | null` (a `UnionTypeNode` containing the `undefined`/`null` keyword or `null` literal type),
scoped to `domain/`, `use-cases/`, `bootstrap/`, `interfaces/` — same scope as Python.
`infrastructure/` stays exempt (an adapter's own injectable test seam over a surface it does not
own). Scope is constructor parameters only: an optional/nullable parameter on a regular METHOD is
legal, matching Python's "value vs. collaborator" line.

## CA-15 in TypeScript form

No `await` and no `async` function/method/arrow ANYWHERE in the wiring module file (not just
inside `wire()` itself — same as Python's whole-module scan, since a stray `async` helper method
elsewhere in the composition-root class is just as much a smell), nor in any file under
`config.factoriesDir` (default `bootstrap/factories`): a feature factory is the builder split by
feature, so `current: async () => await source.read()` handed out by a factory fails like the same
line in `wire()`. Detected via `ts.SyntaxKind.AwaitExpression` and an `AsyncKeyword` modifier on
any function-shaped node. `container.ts` and `server.ts` stay out of scope: they await by design.

## CA-17 in TypeScript form

`setInterval(...)`, or a `while (true)` / `for (;;)` under `use-cases/` whose body WAITS: any
`await`, or a call to `setTimeout`/a callee named `sleep`/`delay`. `bodyWaits` does not descend
into a nested function/lambda/closure body (a wait inside a callback the loop merely passes along
is not the loop itself waiting) but DOES descend into a nested loop (it shares the outer loop's own
synchronous control flow). A `break`/`return` inside no longer exempts a waiting loop — a daemon
that breaks on a stop flag is still a daemon. A synchronous infinite-form loop with no wait (a
greedy match/scan loop, `break` or not) stays legal: it is a parse loop, not a trigger. D: the first
version exempted any loop with its own `break` (`_OwnBreakFinder`'s TS twin), which let exactly the
break-on-stop-flag daemon shape through that this correction exists for.

The fix is a trigger class in an entry-point ring: `interfaces/<trigger>/` (e.g.
`src/interfaces/scheduling/reindex-timer.ts`), named `<Thing>Timer` / `<Thing>Consumer`, taking
the interactor in its constructor and calling it inward — not a `*Driver` in `infrastructure/`
(CA-22 rejects a loose module there).

## CA-21 in TypeScript form

Scans every file in the `infrastructure` ring for a non-type-only import edge whose target
resolves inside the `use-cases` ring. Legal only when the first path segment past `use-cases/` is `ports`, `dto`, `errors`, or
`config` (`CA21_ALLOWED_USE_CASES_MODULES`) — an interactor (`use-cases/<feature>/*.ts`) or a
policy (`use-cases/<feature>/policies/*.ts`) fails; the first-segment rule covers any depth. No exemption: triggers live in `interfaces/<trigger>/`
(CA-17), and CA-22 keeps everything else out of `infrastructure/`.

## CA-22 in TypeScript form

Every file `ctx.files()` puts in the `infrastructure` ring must sit under `Config.providersDir` or
`Config.repositoriesDir`, under a `Config.generatedDirs` or `Config.mechanismDirs` entry, or be `Config.settingsFile`
(`src/infrastructure/env.ts`). The kit uses no `index.ts` barrels, so none is allowed; a project
that wants one registers it as an RP-3 exception. Anything else — a `*-driver.ts`, a
`retrieval-log-writer.ts`, a helper shared by two providers — fails: it sits outside every import
contract keyed off those sub-dirs (CA-07, CA-21), and is the natural hiding place for an edge
like "provider imports repository". Fix by what the module does: lifecycle/SDK → `providers/`;
implements a port over a provider → `repositories/`; tech-agnostic machinery shared by
repositories → a declared mechanism dir (`mechanismDirs`); triggers a use case →
`interfaces/<trigger>/`. An adapter needing another store's capability → a narrow interface owned
by the consumer, satisfied structurally by the concrete repository, wired in bootstrap — never an
import of it.

`mechanismDirs` (relative to `srcRoot`, default `[]`, RP-8) declares tech-agnostic machinery
repositories share (e.g. `infrastructure/write-behind`). The widening carries its own tripwires,
same rule id (type-only edges included in all of them):

- each entry must sit strictly under the `infrastructure` ring path, be disjoint from (not equal
  to, containing or contained by) `providersDir`, `repositoriesDir`, every `generatedDirs` entry
  and `settingsFile`, and appear once — else a line-0 config finding "mechanism dir `<dir>` must be
  a sub-dir of infrastructure/ disjoint from providers/, repositories/ and generated dirs", and the
  entry widens nothing (so `["infrastructure"]` cannot switch the loose-module check off);
- a declared dir with no file fails at line 0 ("matches no source file");
- a mechanism file importing a project file outside the `utils` ring and its own dir fails, naming
  the specifier. Fix: the store/entity/port knowledge goes into a repository that composes it;
- a mechanism file importing a third-party package fails ("imports third-party `<pkg>`; a
  mechanism is stdlib-only") unless the package is on `thirdpartyAllowEverywhere`; `node:`
  builtins are fine;
- only repositories compose a mechanism: a file under `providersDir` or a generated dir importing a
  mechanism module fails ("provider imports mechanism `<dir>`; only repositories compose a
  mechanism"). Bootstrap may import it to wire it.

## CA-23 in TypeScript form

Config: `placements: {glob, role, classNames}[]` and `bannedTypeSuffixes` (default
`["Driver", "Scheduler"]`), both in `Config` (or `--config` JSON, same keys). `glob` is
repo-root-relative POSIX; `*`/`?` never cross `/`, `**` spans any depth (`globToRegExp`, no deps).
`classNames` is a regex source, fullmatched (`^(?:…)$`); `null` = names unchecked. Over every file
`ctx.files()` yields (generated dirs and `.d.ts` already excluded), first matching row wins:

- (a) no row matches the file → FAIL. Fix: find the row in the placement table; if none fits,
  STOP and ask. Never add a broad pattern (`src/**/*.ts`) — first-match-wins means one broad row
  silently disables every row below it.
- (b) an exported top-level `class`/`interface`/`type`/`enum` (an `export` modifier, or a local
  `export { X }`) whose name does not fullmatch the row's `classNames` → rename or move.
- (c) any top-level type — exported or not — whose name ends in a banned suffix → a loop that
  fires a use case is a `*Timer`/`*Consumer` in `interfaces/<trigger>/`.
- (d) a row matching no file → delete the dead placement.

The kit default is `placements: []`, so an audit of any repo reports `N/A CA-23` until that repo
declares its placements. `init` ships them: the template's table is `PROJECT_PLACEMENTS` in
`arch-checks.ts`, one row per directory with explicit filenames at the roots (`src/main.ts`,
`src/bootstrap/*.ts`, `src/infrastructure/env.ts`) and no catch-all. `projectConfig()` = defaults +
that table; `architecture.test.ts` uses it, and so does the CLI when `--root` is the project
itself. An init'ed project therefore starts adopted and green, and a new kind of file adds one
tight row in the same change.

Interactors and policies get separate rows, policies first (first match wins — the interactor
glob `src/use-cases/*/*.ts` does not cross into `policies/`, but the order keeps that obvious):

```ts
{ glob: "src/use-cases/*/policies/*.ts", role: "pure policy", classNames: String.raw`[A-Z][A-Za-z0-9]*Renderer` },
{ glob: "src/use-cases/*/*.ts", role: "interactor", classNames: String.raw`Create[A-Z][A-Za-z0-9]*` },
```

Both are CLOSED allow-lists holding only the template's own words (`Renderer`, `Create`). A project
adds a role noun (`Fuser`, `Builder`, `Validator`, `Rules`, …), a verb (`Retrieve`, `Reindex`, …) or
`[A-Z][A-Za-z0-9]*Coordinator` (a stateful interactor with several entry methods) deliberately, in
review, when it first has one — never a `\w+`-style catch-all, and never `*Policy` (the category,
not a role: it would let anything into `policies/`). The selftest proves under the template's own
`projectConfig()` that a `*Renderer` in the interactor dir, a `Create*` in `policies/`, and a
`*Policy` in `policies/` each fail CA-23.

## Unlayered / smell-scan mode — and a precision fix from auditing real code

`hasAnyRing` decides whether a repo gets the full layered rule set or the unscoped smell scan
(`SKILL.md` §audit). A single coincidentally-named top-level directory is NOT enough evidence: a
vibe-coded service with nothing but a generic `src/utils/` grab-bag would otherwise be
misclassified as "layered" (because `utils` happens to match one ring's directory name) and buried
in RP-1 "unknown package" noise for every one of its OTHER, unrelated top-level directories — this
is exactly what happened auditing `chat-service` (`src/utils/` alongside a dozen unrelated dirs:
`api/`, `cache/`, `core/`, `db/`, `middleware/`, `nl-to-query/`, `observability/`, `scripts/`,
`services/`, `shared/`, `tools/`, `types/`), producing 18 RP-1 findings and 680 CA-06 findings
before the fix. The rule is now: at least TWO matching ring top-level directories, OR one match
plus the wiring module (`Config.wiringModule`) actually existing on disk (a partial, in-progress
adoption where only `bootstrap/` exists yet).

## Init mutation check

Apply this mutation, run `npm run arch` (or `npx vitest run tests/architecture -t CA-06`), see it
fail naming `file:line`, then revert:

```ts
// src/use-cases/greetings/create-greeting.ts — add a free function outside utils/
function debugDump(x: string): void {
  console.log(x);
}
```

(CA-06 was picked because it needs no live dependency and no existing class to break — the
smallest mutation that proves the tripwire fires, same reason the Python kit picked it.)

## Hook commands

**`.pre-commit-config.yaml`** (local hook, no external repo needed):

```yaml
repos:
  - repo: local
    hooks:
      - id: clean-arch
        name: clean architecture checks
        entry: npx vitest run tests/architecture
        language: system
        pass_filenames: false
        always_run: true
```

**husky + lint-staged is overkill for an always-run check** — a plain `.git/hooks/pre-commit` (no
framework) or a one-line lefthook entry is enough:

```yaml
# lefthook.yml
pre-commit:
  commands:
    clean-arch:
      run: npx vitest run tests/architecture
```

**Plain `.git/hooks/pre-commit`:**

```sh
#!/bin/sh
set -e
npx vitest run tests/architecture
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
      - uses: actions/setup-node@v4
        with:
          node-version: 24
      - run: npm ci
      - run: npm test
      - run: npm run typecheck
```

## Audit command

```sh
node tests/architecture/arch-checks.ts --root <repo-root> [--config <json>] [--format text|json] [--write-baseline]
```

Exit code 1 on any FAIL/finding (matches `SKILL.md` Mode: audit report shape — FAIL/REVIEW, ranked
S1→S4). Read-only; never writes except `--write-baseline`. Resolves `typescript` from the target
repo first (see §The one dependency above), so it audits a repo whose `node_modules` was never
installed for THIS skill, only for itself — and even a repo with no `typescript` at all, via the
skill's own fallback copy.

## Docs check

Not an architecture rule: no CA id, no baseline. `tests/docs/docs-check.ts` (stdlib only,
erasable TypeScript) checks the knowledge base `references/project-docs.md` lays out;
`tests/docs/docs.test.ts` runs it inside `npm test`, one test per check (`npx vitest run tests/docs
-t links`); `npm run docs` is the CLI.

| Check | Fails on |
|---|---|
| `required` | a missing required file or directory (`requiredFiles`, `requiredDirs`; an empty dir needs a `.gitkeep`) |
| `agents-size` | `AGENTS.md` over `agentsMaxLines` (150) lines |
| `reachable` | `AGENTS.md` not linking `docs/README.md` and `ARCHITECTURE.md`; a `docs/**/*.md` not reachable from `docs/README.md` through relative links (a link to a directory means its `index.md`, else `README.md`); a file in the frozen `docs/legacy/` its `index.md` does not list, or that folder without an `index.md` |
| `links` | a relative link (inline, image or reference definition; code spans and fenced blocks skipped; URLs and bare anchors ignored) in `AGENTS.md`, `CLAUDE.md`, `ARCHITECTURE.md` or `docs/**` that does not resolve; `docs/legacy/` is exempt, its `index.md` is checked |
| `generated` | a declared generated doc that is missing, whose command fails, or whose content differs from the command's stdout; a file under `docs/generated/` (besides its `README.md`) no generator declares |

Config: `defaultConfig()` at the top of `docs-check.ts` (the project owns its copy), or `--config
<json>` with the same camelCase keys. A generated doc is declared as `generators: [{doc:
"docs/generated/<name>.md", command: "<prints it>"}]`; the command runs under `sh` from the root.

```sh
node tests/docs/docs-check.ts --root <repo> [--config <json>] [--format text|json]
```

Exit 1 on any finding, in the kit's `FAIL / what / fix` shape; `fix` carries the remediation. The
template ships its knowledge base filled for the example service, so it passes as copied.
Selftest: `selftest/typescript/docs-check.test.ts` (the template's knowledge base is the clean
fixture; each failure mode plants one change in a temp copy).
