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

None.

## Completed

None.
