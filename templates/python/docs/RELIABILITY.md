# Reliability

Runtime and operational invariants: what must stay true in production, and what enforces each. An
invariant with no enforcement is a gap in [QUALITY_SCORE.md](QUALITY_SCORE.md).

## Runtimes

| Entry point | Runs as | Lifecycle |
|---|---|---|
| `app/main.py` | one uvicorn process (FastAPI) | `ContainerBuilder.wire()` builds, `Container.start()` opens, `aclose()` reverses (CA-15) |

## Invariants

| Invariant | Why | Enforced by |
|---|---|---|
| Boot is two-phase: wiring opens nothing; start opens in order; close reverses | a half-built graph leaks connections | CA-15, CA-14 |
| Fail loud at boot; no degraded mode | a missing dependency must not surface in production | CA-10 |
| Notifications off → the Null Object notifier, chosen once in wiring | no nullable-collaborator branches at runtime | CA-13 |

## Atomic write sets (CA-27)

None yet: every write touches one record.

## Sagas (CA-28)

None yet: no work spans stores or services. The runner ships in `app/utils/saga.py`.

## Failure modes

| Failure | Effect | Detection | Response |
|---|---|---|---|

None recorded.
