# Core beliefs

Agent-first operating principles for the greeting service. One line each plus why. Changing one is
a design decision: record it in [index.md](index.md).

1. **The repository is the system of record.** What is not in the repo does not exist for an agent: decisions, plans and findings land in `docs/`, not in chat or tickets.
2. **A map, not a manual.** [AGENTS.md](../../AGENTS.md) points; the docs hold the detail; an agent reads what its task needs.
3. **Mechanical over conventional.** A rule that matters has a check; a firing check is a stop, never a narrowing.
4. **Behaviour changes are explicit.** A refactor freezes behaviour; a deviation is numbered in its plan.
5. **One fact, one home.** Link, don't copy.
6. **Plans are versioned artifacts** with progress and a decision log ([PLANS.md](../PLANS.md)).
7. **Verify, then relay.** A report (an agent's or a person's) is checked against the evidence before it drives a decision.
