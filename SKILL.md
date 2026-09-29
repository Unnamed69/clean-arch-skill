---
name: clean-arch
description: Clean Architecture with constructor DI and mechanical tripwires for Python, TypeScript and Go services. Use when scaffolding a new project or service that should start layered (init); when refactoring a vibe-coded codebase toward clean architecture, ports/adapters, dependency injection, or a composition root (refactor); or when auditing a codebase for architecture violations such as wrong-direction imports, service locators, nullable collaborators or async wiring (audit).
---

# clean-arch

Three modes: `init`, `refactor`, `audit`. Rules are defined once in `references/rules.md`
(ids `CA-01`…`CA-25`); every step below cites them by id.

## Step 0 — every mode

1. Detect language at the target root: `pyproject.toml`/`setup.py` → python; `tsconfig.json` or `package.json` with TS deps → typescript; `go.mod` → go. Several, or a monorepo → ask which service directory, one at a time.
2. Read `lang/<lang>.md`. It supplies: ring directory names, idiom mapping (port interface, named immutable record, Null Object, lifecycle pair), the §Checks table (rule id → tool/test → command), the arch test command, the init mutation check, and hook commands.
3. Read `references/rules.md` layer map + severity table.

Done when: language fixed, lang file and rulebook read.

## Mode: init

1. Copy `templates/<lang>/` into the target; rename the package/module placeholder to the project name.
2. Run the arch test command from `lang/<lang>.md`.
3. Mutation-check one tripwire: apply the mutation `lang/<lang>.md` names for init (e.g. a free function doing I/O in a use case, CA-06), see it fail naming `file:line`, revert.
4. Keep the template's placement manifest (CA-23) adopted. Every file the rename step moved or added needs its row, and the manifest stays green. Interactors go in `use_cases/<feature>/` (verb-first), the pure policies they compose in `use_cases/<feature>/policies/` (role noun); each row's allow-list holds only the project's own verbs / role nouns, extended deliberately, in review.
5. Write `docs/architecture.md` (with "Where does new code go", mirroring the manifest) and the service-root agent rules file (`CLAUDE.md`/`AGENTS.md`), both from `references/project-docs.md`, filled for this project. When the service is nested, add the one-line pointer to the repo-root `CLAUDE.md`/`AGENTS.md`.
6. Optional, opt-in: hook/CI/agent stop-gate install (see below).

Done when: full test suite and arch checks green (CA-23 adopted, not N/A); the mutation check went red then green; the architecture doc and the agent rules file are written.

## Mode: refactor

Follow `references/refactor-playbook.md` step 0 → 7, in order. Key constraints it enforces:
behaviour frozen; one commit per step, green at each; a rule's tripwire lands with the rule;
ratchet baseline from step 2 that only shrinks; packet-sized delegation with main-session review.

Done when: playbook step 7 criteria met (no baseline file, every rule id green or recorded review-only, CA-23 adopted, project docs and service-root agent rules file written).

## Mode: audit

1. Run every check in `lang/<lang>.md` §Checks against the target (read-only; do not fix unless asked).
2. For each finding emit `{rule id, file:line, what, suggested fix}` — the fix text comes from the rule's **Fix** in `references/rules.md`.
3. Rules whose Tripwire is review-only (or a mechanical check the project lacks): inspect by reading; report as **review**, never **fail**.
4. Rank: severity class S1 → S4 (`rules.md` §Severity), then by count per rule. Group repeated hits of one rule under one heading with all `file:line`s.
5. End with: which tripwires are missing from the project (rule id + what to add), and unresolved questions.

Report shape:

```
FAIL  CA-15 composition-root-wires  src/bootstrap/container_builder.py:88
      what: await pool.open() inside wire()
      fix:  move to Container.start(); wire() constructs only
REVIEW CA-05 constructor-injection  src/use_cases/reindex.py:40
      what: constructs SemanticObjectBuilder() inside __init__
      fix:  take it as a constructor parameter; build it in wire()
```

Done when: every rule id in `rules.md` was checked or explicitly marked n/a with a reason; findings ranked.

## Hook / CI install — separate, opt-in, every mode

Only after the mode's own steps are done, and only by following `references/enforcement-and-hooks.md`
§Install protocol: show the warning block, ask the user and wait for an explicit choice, install only what was chosen,
record the decision in `docs/architecture.md`. Never install without an explicit user choice.
Choices: pre-commit hook, CI job, and (Claude Code only) the agent stop-gate: a `Stop`/`SubagentStop`
hook so no turn ends while the arch gate is red (§Agent stop-gate).

Done when: decision recorded (including "tests only").

## Guardrails

- Keep checks convention-based (ring directory globs). If a check would need per-component registration, redesign it; the only registration points are RP-1…RP-8 in `references/enforcement-and-hooks.md` (RP-7 = one placement row per KIND of file, CA-23; RP-8 = one `mechanism_dirs` entry per mechanism dir, CA-22).
- Keep rule text in `references/rules.md` only; project docs carry ids + one line.
- Behaviour changes found during a refactor go in the plan as numbered deviations, not silently into a refactor commit.
