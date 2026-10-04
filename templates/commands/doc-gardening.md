---
description: Doc-gardening pass — find docs that drifted from the code, fix the docs only, report.
argument-hint: "[doc, folder or area; default: the whole knowledge base]"
---

# Doc-gardening

Scope: $ARGUMENTS (empty = every doc reachable from `AGENTS.md`). Installed from the clean-arch
skill (`templates/commands/doc-gardening.md`); layout and templates: its `references/project-docs.md`.

## Rules

- Fix docs only. Never change code, tests, check config or the placement manifest; never hand-edit
  a generated doc (rerun its declared command). No git writes; the user commits.
- The code is the truth about behaviour. A doc that states a DECISION the code violates (a design
  doc, ARCHITECTURE.md, a security finding) is not "fixed" to match the code: report the violation.
- One fact, one home: replace a duplicated fact with a link to its home. Never add a new doc unless
  a fact has no home; then STOP and propose where it goes.
- Never edit `docs/legacy/` content; only its index (a superseded row links its successor).
- Every claim you change cites its evidence (`file:line`, a command and its output).

## Steps

1. Run the docs check (`<docs check command>`); fix its findings first (orphans, broken links,
   stale generated docs, an `AGENTS.md` over the cap).
2. For each doc in scope, check every concrete claim against the code:
   - paths, type names, commands, scripts, env vars, routes, entry points exist as written;
   - tables that mirror config match it row for row: ARCHITECTURE.md "Where does new code go" vs the
     placement manifest, registration points and tolerated exceptions vs the arch-check config,
     rules in force vs the kit's rule ids;
   - product specs vs the feature folders and entry points; RELIABILITY.md invariants vs what
     enforces them; QUALITY_SCORE.md grades vs the tests and tripwires that exist.
3. Plans: an active plan whose STATUS says done → propose moving it to `completed/` (report only).
   A tech-debt row whose item no longer exists in the code → delete the row, citing the evidence.
4. `AGENTS.md` near or over its cap, or holding detail → move the detail to the doc that owns it.
5. Update "Last verified" (design-docs index) and "Reviewed" (QUALITY_SCORE.md) for what you checked.
6. Rerun the docs check and the gate (`<test command>`); a docs-only change must leave both green.

## Report

| Doc | Claim | Was | Now | Evidence |
|---|---|---|---|---|

Then: decisions the code violates (not fixed, for the user); proposed moves (plans to `completed/`,
new homes for orphaned facts); what was out of scope or could not be verified.
