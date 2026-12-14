# Adding an app: a second composition root

Read before writing any file when a service gets a second runnable app beside an existing one: an
operator CLI next to an HTTP server, a queue worker next to a Lambda, a cron job next to an API.
The rule is CA-29 (`references/rules.md`); this file is the order of work, the file shapes, the
tests and the traps. Spellings below are TypeScript; Python and Go use the same names in their idiom
(`lang/<lang>.md` §Idiom mapping).

## First: is it an app or an outsider?

This file is for an **app**: a process that runs the service's use cases behind another transport.
A tool that runs none of them is an outsider (`references/rules.md` §Scope) and none of the steps
below apply to it: no builder, no container, no settings record, no `interfaces/cli/` command.

| The new process | It is | Do |
|---|---|---|
| an operator CLI whose commands call the core's interactors (retry an event, remap an account) | an app | the steps below |
| a queue worker, a cron job, a Lambda running the core's use cases | an app | the steps below |
| a schema migrator: open the database, run the migration library, exit | an outsider | one entry file that calls the library (`cmd/migrate/main.go`) |
| a code generator, a one-off backfill or export with no rule the core owns | an outsider | a direct script |
| a data copy that needs a mapping or a validation the core already holds | an app for that part | keep the rule in the core and call it; never copy it into the tool |

## Target shape

```
bootstrap/
  container-builder.ts        the contract: AppContainer + ContainerBuilder<C>; nothing else
  http-container-builder.ts   HttpContainerBuilder implements ContainerBuilder<HttpContainer>
  http-container.ts           HttpContainer implements AppContainer
  cli-container-builder.ts    CliContainerBuilder implements ContainerBuilder<CliContainer>
  cli-container.ts            CliContainer implements AppContainer
  factories/
    flags-factory.ts          FlagsFactory: one feature's wiring, shared by both builders
infrastructure/env.ts         HttpEnv, CliEnv: each validates only what its own graph reads
interfaces/cli/               the CLI's commands (driving adapters, like http handlers)
main-http.ts, main-cli.ts     one entry point per app
```

```ts
/** A built application: opens its providers on `start()`, releases them on `close()`. */
export interface AppContainer {
  start: () => Promise<void>
  close: () => Promise<void>
}

/** Every app's composition root; `wire()` builds the graph and opens nothing (CA-15). */
export interface ContainerBuilder<C extends AppContainer> {
  wire: () => C
}
```

The import graph is a fan, never a chain: each `main-<app>` imports its own builder; each builder
imports the contract, its own container, the factories it uses, and the adapters it wires. No
builder imports another builder or another app's container.

## Steps

1. **Inventory the new app's graph.** From the commands or handlers it must expose, list the
   interactors they call, the ports those need, the adapters behind the ports, the providers behind
   the adapters, and the settings those providers read. Add the safety pieces the app needs that the
   existing one does not (an operator CLI pointed at a database by hand needs a production guard).
   Done when every setting the new app reads is named, and every module of the existing graph is
   marked "used" or "not used" by the new app.
2. **Contract and rename.** Create `container-builder.ts` holding only the contract; rename the
   existing builder and container to `<App>ContainerBuilder` / `<App>Container`, implementing it.
   Pure rename, behaviour frozen, one commit; every existing test still green.
3. **Factories for the shared slice.** Move each feature's wiring that both apps use out of the
   existing builder into `bootstrap/factories/<feature>-factory.ts` (`<Feature>Factory`, constructor takes
   config records and collaborators, one method returns the interactors). The existing builder calls
   it; its graph is unchanged. A factory wires and never works (CA-15): no `await`, no closure that
   calls two graph objects. Done when the factory imports no builder and no container.
4. **The new app's settings record.** `<App>Env` in the settings module validates only step 1's
   settings, with its own defaults. Load it from an injected source so the parser is unit-testable:
   `<App>Env.load({ argv, processEnv, readFile })`. An env file is read only when a flag names it,
   never `.env` by default; the shell env beats the file; `process.env` is never written. Name the
   flag `--env-path=`: Node (≥ 20) treats `--env-file=` as its own flag even after the script name,
   and a missing file exits 9 before your code runs.
5. **The new builder and container.** `wire()` builds exactly step 1's graph through the factories
   and opens nothing. Lifecycles in boot order, the guard first. `start()` opens them in order and,
   when one fails, closes the ones already opened and rethrows; `close()` closes in reverse.
6. **The entry point.** Cheap answers first, from static metadata on the command classes: help,
   an unknown command and a usage error print and exit with no settings read and no connection.
   Then `load → wire() → start() → run → close()` in `finally`, with stable exit codes (CLI: 0 ok,
   1 failure, 2 refused input).
7. **Remove what only the new app needed from the old one.** Override slots, container fields,
   statics and settings added to the existing root for the new app go. Done when the step-8
   property test passes.
8. **Tests: the CA-29 tripwire.**
   - Settings: only the required settings → defaults; one missing → throws naming it; the file
     flag read; shell env beats the file; no flag → `readFile` never called.
   - Wiring: the builder wires from exactly those settings, opens nothing, and its lifecycles are
     exactly the app's (guard first).
   - Container: `start()` opens in order, a failing open closes the opened ones, `close()` reverses.
   - Property: the other app's container has no property of this app (`commands`, `interactors`).
   - Real process: spawn the entry point with `cwd` a temp dir outside the repo and an env holding
     only the app's settings (plus `PATH`): `--help` exits 0; a real command against a test store
     works; a `.env` file in that temp dir is ignored; a production target is refused before any
     write. This is the only test that sees import-time side effects and implicit `.env` reads.

## Traps

Each row happened in one PR (CA-29 Why); each patch looked green and the next review found the next
defect.

| Tempting move | What breaks | Instead |
| --- | --- | --- |
| `Builder.forCli()` plus override slots (`store?`, `legacyBoot?: Lifecycle \| null`) | the old graph's boot work (migrations, DDL, a second connection) still runs, before the guard; a "refuses production" test can pass for the wrong reason | the app's own builder (steps 2, 5) |
| reuse the old settings object: throwing getters, optional fields, dummy values | the old app's validation weakens, or the new app needs secrets it never uses | the app's own settings record (step 4) |
| add `commands` (or `interactors`) to the old container | the old app carries fields it never reads; tests start reaching into the container | the app's own container (step 5) |
| shared wiring as a static on builder A, called by builder B | B imports A and everything A imports | a feature factory (step 3) |
| in-repo tests only | the repo's `.env` and cwd hide a module that reads config at import time; the app crashes on an operator's machine | the real-process test (step 8) |
| `--help` routed through the wired app | help needs settings and a connection | cheap answers first (step 6) |

## Review: read the import closure

Before approving, list the new entry point's transitive imports and check each against step 1's
inventory: TypeScript `npx madge --ts-config tsconfig.json src/main-cli.ts`, Python `python -X importtime -c "import app.main_cli" 2>&1`, Go `go list -deps
./cmd/cli`. A module of the other app's graph in that list (its builder, a legacy boot, a config
module that parses at import) is a CA-29 finding even when every test is green.

## Placement (CA-23)

A second app adds kinds of file: a row for `bootstrap/factories/*-factory.ts` (`*Factory`; the
bootstrap root row never admits `*Factory`, so a factory left at the root fails it), the new builder
and container names in the bootstrap row, `main-*.ts`, and the new driving adapters (`interfaces/cli/*-command.ts`,
`*Command`). Each row lands with the first file of its kind, in the docs table and the manifest.
