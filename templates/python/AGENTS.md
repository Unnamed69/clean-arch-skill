# greeting service — agent map

Example service the clean-arch skill's Python template ships: `POST /greetings` renders a greeting
for a name, stores it in memory and, when notifications are on, notifies a webhook. One uvicorn
process (FastAPI).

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
| Install | `uv sync` |
| The gate (everything) | `uv run pytest -q && uv run ruff check . && uv run mypy app tests/support` |
| Architecture only | `uv run pytest tests/architecture -q` |
| Docs check | `uv run pytest tests/docs -q` |
| Run locally | `uv run python -m app.main` |

## Repo map

| Path | Holds |
|---|---|
| `app/` | the rings ([ARCHITECTURE.md](ARCHITECTURE.md)) |
| `tests/architecture/` | architecture checks |
| `tests/docs/` | docs check |
| `tests/unit/`, `tests/support/` | unit tests and the fakes they share |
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

<Cadence>: run `/doc-gardening` (`.claude/commands/doc-gardening.md`); it fixes drifted docs only and reports.
