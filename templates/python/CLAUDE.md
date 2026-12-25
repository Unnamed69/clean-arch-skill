# greeting service — agent rules (mandatory)

Python service, Clean-Architecture rings. Source of truth: [ARCHITECTURE.md](ARCHITECTURE.md) (rings, "Where does new code go", registration points); map: [AGENTS.md](AGENTS.md). Rule ids `CA-xx` come from the `clean-arch` skill. The rings govern `app/` only: a tool outside it that runs no use case (a migrator, a generator, a script) calls its libraries directly, with no port, provider or placement row (ARCHITECTURE.md "Outside the source root").

## Ring map (imports point inward only)
- `app/utils/` (0, stdlib) → `app/domain/` (1) → `app/use_cases/` (2: `<feature>/` interactors, `<feature>/policies/` pure policies, `ports/`, `dto/`)
- `app/interfaces/` (3: `http/` — entry points that call use cases)
- `app/infrastructure/` (sibling of interfaces; neither imports the other): `providers/`, `repositories/`, `settings.py` — nothing else at its root
- `app/bootstrap/` (composition root) → `app/main.py`

## Placement
- Before creating any file, class or module: find its row in ARCHITECTURE.md "Where does new code go" and state the row in your plan/report.
- No row fits → STOP and ask the user. Never park a file at a package root, never add an exemption, never widen a check, contract or placement row.
- A new kind of file needs a new ARCHITECTURE.md row AND a new `PROJECT_PLACEMENTS` row in `tests/architecture/arch_checks.py`, in the same change.
- A docstring/comment explaining why a file lives where it does is itself a finding — stop and report it.
- An adapter needing another store's capability → a narrow Protocol owned by the consumer, satisfied structurally by the concrete repository, wired in `app/bootstrap/container_builder.py` — never an import of it; a repository never imports a sibling repository.

## Naming
- Handlers `*Handler`; triggers `*Timer` / `*Consumer` in `app/interfaces/scheduling/` (never `*Driver` / `*Scheduler`).
- Providers `*Provider` in `providers/<tech>/`; repositories `<Tech><Thing>Repository` in `repositories/<tech>/`.
- Interactors in `app/use_cases/<feature>/`, named verb-first (`CreateGreeting`); pure policies in `app/use_cases/<feature>/policies/`, named for their role noun (`GreetingRenderer`). Never a `*Policy`/`*Service` catch-all.
- The interactor verbs and policy role nouns are closed allow-lists in `tests/architecture/arch_checks.py`. A new verb or noun is added there deliberately, in review — never widened to `\w+`.
- Ports name the abstraction, never the technology. File name = the main type's name in snake_case.

## Collaborators
- Collaborators arrive through constructors; `wire()` builds the graph and opens nothing. Settings and SDK imports only in `providers/`. Handlers take use cases, never ports.
- Writes that must succeed together in one store: one port method named for the write set; the adapter owns the transaction and no session crosses a port (CA-27).
- Work spanning stores or services: a saga on `SagaRunner` (`app/utils/saga.py`) — compensatable steps, at most one pivot, retryable steps; ids and idempotency keys computed before step 1 (CA-28).

## Gate
`uv run pytest tests/architecture -q` and `uv run pytest tests/docs -q` (both part of `uv run pytest -q`).
- A tripwire fails → STOP and report it verbatim. Never narrow, skip or exempt it, and never edit the check to make your change pass.
- Comments terse: what + params + load-bearing contract; no plan/revision/refactor-history citations.
- No `not (...)` over an `and`/`or`: extract a named predicate (`while not self._drained()`). Never De Morgan it into `not a or not b`. Simple inline mixes (`n < max and not stopping`) are fine.
- No boolean parameter on a function, method or interface method: pass what the flag was worked out from, a named value, or split the function in two (CA-30). A boolean result or record field is fine.
- Tests are not restricted while a change is written. Once it is finished, at review: delete the tests that only showed something was built or wired, the tests of a fake or a test helper itself, and the tests that a fake and the real adapter agree (CA-31, review only). A test of a decision the product makes stays; so does every tripwire.

@AGENTS.md
