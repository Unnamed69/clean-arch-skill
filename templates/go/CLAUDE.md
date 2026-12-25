# greeting service — agent rules (mandatory)

Go service, Clean-Architecture rings. Source of truth: [ARCHITECTURE.md](ARCHITECTURE.md) (rings, "Where does new code go", registration points); map: [AGENTS.md](AGENTS.md). Rule ids `CA-xx` come from the `clean-arch` skill. The rings govern `internal/` only: a tool outside it that runs no use case (a migrator, a generator, a script) calls its libraries directly, with no port, provider or placement row (ARCHITECTURE.md "Outside the source root").

## Ring map (imports point inward only)
- `internal/utils/` (0, stdlib) → `internal/domain/` (1) → `internal/usecases/` (2: `<feature>/` interactors, `<feature>/policies/` pure policies, `ports/`, `dto/`)
- `internal/interfaces/` (3: `http/` — entry points that call use cases)
- `internal/infrastructure/` (sibling of interfaces; neither imports the other): `providers/`, `repositories/`, `settings.go` — nothing else at its root
- `internal/bootstrap/` (composition root) → `cmd/app/main.go`

## Placement
- Before creating any file, type or package: find its row in ARCHITECTURE.md "Where does new code go" and state the row in your plan/report.
- No row fits → STOP and ask the user. Never park a file at a package root, never add an exemption, never widen a check, contract or placement row.
- A new kind of file needs a new ARCHITECTURE.md row AND a new `placements` row in `archcheck.json`, in the same change.
- A doc comment explaining why a file lives where it does is itself a finding — stop and report it.
- An adapter needing another store's capability → a narrow interface owned by the consumer, satisfied structurally by the concrete repository, wired in `internal/bootstrap/wire.go` — never an import of it; a repository never imports a sibling repository.

## Naming
- Handlers `*Handler`; triggers `*Timer` / `*Consumer` in `internal/interfaces/scheduling/` (never `*Driver` / `*Scheduler`).
- Providers `*Provider` in `providers/<tech>/`; repositories `<Tech><Thing>Repository` in `repositories/<tech>/`.
- Interactors in `internal/usecases/<feature>/`, named verb-first (`CreateGreeting`); pure policies in `internal/usecases/<feature>/policies/`, named for their role noun (`GreetingRenderer`). Never a `*Policy`/`*Service` catch-all.
- The interactor verbs and policy role nouns are closed allow-lists in `archcheck.json`. A new verb or noun is added there deliberately, in review — never widened to a catch-all.
- Ports name the abstraction, never the technology. File name = the main type's name in snake_case.

## Collaborators
- Collaborators arrive through `New`/`NewX` constructors; `Wire()` builds the graph and opens nothing. Settings and SDK imports only in `providers/`. Handlers take use cases, never ports.
- Writes that must succeed together in one store: one port method named for the write set; the adapter owns the transaction and no session crosses a port (CA-27).
- Work spanning stores or services: a saga on `SagaRunner` (`internal/utils/saga.go`) — compensatable steps, at most one pivot, retryable steps; ids and idempotency keys computed before step 1 (CA-28).

## Gate
`go test ./tools/archcheck/... -run TestArchitecture` and `go test ./tools/docscheck/...` (both part of `go test ./...`).
- A tripwire fails → STOP and report it verbatim. Never narrow, skip or exempt it, and never edit the check to make your change pass.
- Comments terse: what + params + load-bearing contract; no plan/revision/refactor-history citations.
- No `!(...)` over `&&`/`||`: extract a named predicate (`for !q.drained()`). Never De Morgan it into `!a || !b`. Simple inline mixes (`n < max && !stopping`) are fine.
- No boolean parameter on a function, method or interface method: pass what the flag was worked out from, a named value, or split the function in two (CA-30). A boolean result or record field is fine.
- Tests are not restricted while a change is written. Once it is finished, at review: delete the tests that only showed something was built or wired, the tests of a fake or a test helper itself, and the tests that a fake and the real adapter agree (CA-31, review only). A test of a decision the product makes stays; so does every tripwire.

@AGENTS.md
