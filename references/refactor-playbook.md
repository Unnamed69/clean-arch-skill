# Refactor playbook: vibe-coded → layered, DI'd, tripwired

Rules are cited by id from `references/rules.md`. Language mechanics from `lang/<lang>.md`.
Enforcement mechanics (ratchet baseline, registration points) from `references/enforcement-and-hooks.md`.
Docs layout and templates from `references/project-docs.md`. "The plan" is the exec-plan folder
`docs/exec-plans/active/<plan>/` (plan.md, STATUS.md with progress and decision log, `packets/`,
LESSONS.md), moved to `docs/exec-plans/completed/` when step 7 is done.

## Ground rules

- One commit per step (large steps: one commit per packet). Gate green at every commit: tests + linter + arch checks.
- A rule's tripwire lands in the same commit as the rule. No rule exists "by convention" for even one commit.
- The `CLAUDE.md` agent rules change in the same commit as what they describe: a rule, naming or placement row, ring or gate command is in that file the commit it is enforced. Written at step 0, refined every step, finalised at step 7.
- Behaviour frozen throughout. Every deliberate deviation gets a numbered entry (D1, D2…) in the plan with where it shows.
- No shims that outlive their step. A delegate left for one commit is deleted in the next, and the plan says which. A transitional item that must span steps names the step that removes it and has a row in `docs/exec-plans/tech-debt-tracker.md` until that step deletes both.
- Security defects found on the way are recorded in `docs/SECURITY.md` §Findings (route or file, missing check, evidence) and surfaced to the user — never fixed in a refactor commit; the fix is a separate, user-approved change.
- Every rule in `rules.md` is in scope from step 2. Do not scope a rule to "the Postgres ports first" or "the reported file only" — apply it to every instance, scanning directories.

## Packet-sized delegation

- Slice each step into packets one agent can finish: ≤~15 files, one concern, its own green gate.
- Brief per packet: rule ids in force, exact files, the gate command (the project's gate AND the kit audit with the project's config), the tripwire to add or tighten, the characterization tests that must stay green.
- Main session after every packet: read the diff, rerun the full gate itself (never trust the report alone), run integration tests when a constructor signature changed (CA-19), then brief the next packet.
- The full gate includes the kit audit (`lang/<lang>.md` audit CLI, `--config` = the project's config) after EVERY packet, not only the project's own gate. A placement the project gate accepts can still fail a kit rule: chat-v2 P1's `infrastructure/write_behind/` passed the repo gate and failed CA-22 two packets later (chat-v2 `28e44cd7`).
- Briefs are files in the plan folder (`packets/<id>.md`), each linking one common-rules file, and STATUS.md's ledger links each brief; pass the path, never stream a large spec as one tool payload.
- Every packet brief carries the same common-rules file: pure refactor, no test assertion weakened, the exact gate (only the project's real gate tools — an agent told to run a formatter the repo doesn't use reformats unrelated lines), no git writes, and **"if a tripwire fires and this packet doesn't cover it, STOP and report file, test and why — never edit the check"**. chat-v2: an agent exempted every `while True` with a `break` to get a move green, and reported it as "strictly more precise".
- Checkpoint between packets with `git add -A` (stage, don't commit): the next packet's work is then exactly the unstaged diff, and a rejected packet is `git checkout -- <files>` back to the checkpoint.
- Verify a "pure move" mechanically, not by reading: rename similarity in `git diff -M --cached`, or an AST comparison of every moved function against `HEAD` (chat-v2's 983-line builder split: 37 identical, 7 differing only by `self.`→`run.`).
- **Design first, code second (R13).** Every packet brief asks for a design list BEFORE any code. For each new file or class the list names: the path, the type name, its ring, and its placement row (the glob from the project's `placements` manifest / `ARCHITECTURE.md` "Where does new code go"). A file that fits no row is written as "none fits → STOP", and the agent must not create it. The reviewer checks the list against the manifest, the naming rules AND the kit's placement rules (CA-22 allowed dirs, CA-17 trigger home), and code starts only after the list is approved. A new top-level infrastructure dir needs an RP-8 (mechanism dir) decision before code; a docstring justifying a file's location = reject. chat-v2: packets that went straight to code produced `PeriodicSweepDriver` at the infrastructure root and `RetrievalLogWriter` beside it, each with every gate green.
- **A firing tripwire is a STOP, never a narrowing.** The brief says: if any architecture check or placement test goes red, stop and report the file, the check and the output verbatim. Never edit, skip, exempt or widen the check or a placement row. The reviewer opens EVERY diff that touches a tripwire, the arch test config, the `placements` manifest or an exceptions/baseline file, and probes it on the original offender and the closest evasion before accepting it. Packet reports that call a narrowing "more precise" are exactly the ones to reject.
- Give every packet whose premise is a judgement call (where a parser belongs, whether a port changes) an investigate-first step 0 with an explicit STOP condition, and re-judge the premise yourself when the report lands. The orchestrator's packet can be the wrong one (chat-v2 P7 moved a schema reader into a generic adapter; rejected, re-homed beside the schema).

## Step 0 — freeze behaviour, open the plan

1. List invariants from README/docstrings (error codes, "never raises", "no degraded mode", idempotency, wire payloads, ids/hashes).
2. Add characterization tests at the wire boundary (HTTP/CLI/queue): status codes, payload bytes, persisted identity values.
3. Record baseline numbers: test count, lint clean, eval metrics if any.
4. Open the plan folder (`references/project-docs.md` (f)): plan.md holds the invariants, steps and numbered deviations; STATUS.md the progress ledger and decision log; LESSONS.md starts empty.
5. Knowledge base: `git mv` every pre-existing doc — `docs/**`, loose top-level `*.md` other than `README.md`/`CHANGELOG.md`/`LICENSE`/`CONTRIBUTING.md`, an `AGENTS.md` that is a manual — unedited into ONE frozen folder, `docs/legacy/`, and write its `index.md` (file, old path, topic; project-docs.md (n)). READMEs inside the source tree stay with their code. Write the required layout with what is true today (`AGENTS.md` as the map, the target rings in `ARCHITECTURE.md`, the security model, the plan listed in `PLANS.md`) and add the docs check (`lang/<lang>.md` §Docs check) to the suite.
6. Agent rules: write `CLAUDE.md` (`references/project-docs.md` (b)) now, with the rules known today — the target ring map, behaviour frozen, the gate (tests, linter, docs check), no git writes by packet agents, and "a firing tripwire or a file no row fits → STOP and report". Leave out sections no rule backs yet; each later step adds its own (see Ground rules). Packet agents load it every turn, so a rule missing from it is a rule they do not know.

Done when: invariants list is in the plan; characterization tests green on the untouched code; baseline recorded; pre-existing docs indexed in `docs/legacy/`; `CLAUDE.md` agent rules written; docs check green.

## Step 1 — survey smells

Walk the code for each smell below; record `file:line` → rule id in the plan.

| Smell (vibe-coded) | Rule |
|---|---|
| Use case imports/constructs a concrete client | CA-01, CA-05 |
| Router/handler imports a DB driver, runs SQL, calls a client | CA-01, CA-16 |
| Orchestrators take untyped `pool, settings, client` positionals; only one or zero interfaces | CA-04 |
| Tests fake the driver by pattern-matching SQL | CA-04, CA-18 |
| Settings/env read all over; cached settings singleton | CA-08 |
| Objects stuffed on a framework state bag, fetched with a fallback | CA-09 |
| Import guards / stub clients from staged delivery | CA-10 |
| Pure logic fused with I/O in one function (cache + LLM + validation; FS + parse + rules) | CA-07, CA-06 |
| Module-level functions holding logic or wiring | CA-06 |
| `X | None` collaborators encoding a flag | CA-13 |
| `getattr(port, "name", default)` | CA-12 |
| Tuples crossing module boundaries | CA-11 |
| Async boot that opens things while constructing | CA-15, CA-14 |
| `while True` + sleep in business code | CA-17 |
| Duplicated private helpers | CA-03 |
| A `domain/rules/` (or `domain/services/`) folder of pure classes each used by one feature; tuned constants in domain | CA-20 |
| A third-party library (NLP, ML, parsing) imported by a "pure" domain class | CA-02, CA-20 |
| An adapter constructed with a use-case class, or reading constants off an algorithm class | CA-21, CA-20 |
| A stateless helper reached through an injected service instance | CA-03 |
| A module loose at the infrastructure root, or a docstring explaining why a file sits outside providers/repositories | CA-22, CA-17 |

Done when: every hit is listed with a rule id and the step that fixes it.

## Step 2 — layer contract in RATCHET mode

1. Create the ring directories (empty packages) — layer tools fail on a missing layer.
2. Add every tripwire from `rules.md` for the language (`lang/<lang>.md` §Checks), in ratchet mode: existing violations are written to the baseline file; new ones fail.
3. Add the unknown-top-level-package check and ring registry (`enforcement-and-hooks.md` RP-1).

Done when: gate green; baseline file committed; introducing one new violation of any rule turns the gate red (verify one, revert).

## Step 3 — extract ports from call sites

1. For each external dependency, write a port interface whose methods are what today's call sites use — not the backend API.
2. Put the records crossing it beside it, named (CA-11). A concept shared by two ports and a domain rule → domain entity.
3. Add `use_cases/errors` base errors; adapters will raise them.
4. Write in-memory fakes of every port in test support.

Done when: every port has ≥1 fake; CA-11 baseline entries for ports = 0; gate green.

## Step 4 — constructor DI + composition root (two-phase boot)

1. Providers: constructor stores config + injected client factory; `open()`/`aclose()` lifecycle pair on every provider (no-op `open()` if lazy).
2. Classes for every component (CA-05, CA-06); monkeypatch seams → constructor params.
3. `wire()` synchronous, constructs everything, opens nothing (CA-15); required-config validation first.
4. `Container(providers in boot order, …)`; `start()` = probe through the port (CA-14) then open in order; `aclose()` reverse.
5. Entry point: `wire()` → `try start() … finally aclose()`; handlers built with interactors, mounted from the container.
6. Delete the service locator (CA-09) and every import guard (CA-10) in this step — not later.
7. Tests: wire with zero live deps; a failed `start()` closes what it opened; test container builder uses the real `wire()` shape with fakes.

Done when: CA-05/06/09/10/14/15 baseline entries = 0; wiring test builds the graph with no network; gate green.

## Step 5 — providers/repositories split, settings only in providers

1. Split each adapter into transport (provider) and parse/map (repository) (CA-07).
2. Runtime types both need (errors, driver-free DTOs) → driver-free sibling module, re-exported by the provider.
3. Settings: one method per config record; inner rings take records (CA-08). SQL → generated queries if CA-18 adopted.

Done when: CA-07/08 baseline entries = 0; import contract passes with no cache; gate green; integration tests green.

## Step 6 — shapes and boundaries

1. Named records on every port (CA-11) — whole ports dir.
2. Null Object per switchable port; flag read once in `wire()` (CA-13).
3. Direct port reads + a conformance test per port (CA-12).
4. Handlers take interactors; missing interactors created (CA-16).
5. Triggers split out of use cases into `interfaces/<trigger>/` as `<Thing>Timer`/`<Thing>Consumer`, started by the server lifespan; interval config to the timer (CA-17).
6. Nothing loose at the infrastructure root: each module goes to `providers/`, `repositories/` or `interfaces/<trigger>/`; an adapter needing another store's capability → a narrow Protocol owned by the consumer, satisfied structurally by the concrete repository, wired in the composition root — never an import of it; stdlib-only machinery goes to a mechanism dir declared in `mechanism_dirs` (RP-8), its store/entity/port knowledge split into the repository that composes it; providers never import a mechanism (CA-22).
7. Transactions behind ports: a session or transaction handle on a port, or session code outside a repository, becomes one port method per write set with the transaction inside the adapter; driver conflicts map to a `use_cases/errors` error and the retry moves to the interactor (CA-27). Same writes, same order: behaviour unchanged.
8. Work spanning stores or services that today runs its steps with try/catch-and-log between them is recorded, not converted: rewriting it as a saga (CA-28) changes what happens on failure, so it goes in the plan as a numbered deviation and lands after the refactor, or in its own approved step.

Done when: all remaining non-S4 baseline entries = 0; gate green.

## Step 6b — place code by what it means, not by whether it is pure

1. List every class under `domain/` with its consumers. Keep entities, value objects, id spellings and shared vocabularies; move each pipeline policy to `use_cases/<feature>/policies/` under the feature whose interactor composes it, named for its role noun (CA-20, CA-23). Interactors join their feature folder (`use_cases/<feature>/`), named verb-first; cross-cutting ones stay at the root.
2. Shared constants reached off an algorithm class → a domain vocabulary module; adapters stop importing policy and take computed inputs as a named record through the port (CA-21).
3. Third-party capability found in domain → port + adapter (CA-01/CA-02); stateless helpers → `utils/` (CA-03).
4. Before each move, list the directory-scoped tripwires on both sides of it (`rules.md` Tripwire hygiene): code moving in may trip one; code moving out may leave one scanning nothing. Widen scopes in the same commit.
5. Splitting a big module into a package: re-export the public names from the package `__init__`/index so callers and tests stay unchanged; break import cycles with type-only imports, never with an import inside a method.

Done when: no domain class has a single-feature consumer without a recorded reason; CA-21 green; tests of moved code moved with it and unchanged except imports.

## Step 7 — tighten

1. Delete the baseline file and ratchet mode; every check is hard.
2. Mutation-verify each tripwire once (re-add the original offender, see `file:line`, revert).
3. Adopt the placement manifest (CA-23) for the final tree, if it was not adopted earlier. Write one narrow row per kind of file and list files at package roots by name. The four sub-checks must go green without a baseline entry. A file that fits no sensible row is a finding: move or rename it, do not write a row for it.
4. Finalise the knowledge base from `references/project-docs.md`: `ARCHITECTURE.md` ("Where does new code go" mirrors the manifest), the `CLAUDE.md` agent rules (the final ring map, placement, naming, collaborators and gate — nothing transitional left), a product-spec row per feature folder, `QUALITY_SCORE.md` grades; a `docs/legacy/` row whose topic a new doc now covers links its successor; the tech-debt tracker holds only what outlives the plan. Copy `templates/commands/doc-gardening.md` to `.claude/commands/`. Add the one-line pointer in the repo-root `CLAUDE.md`/`AGENTS.md` when the service is nested.
5. Offer hook/CI/agent stop-gate install per `references/enforcement-and-hooks.md` §Install protocol.
6. Close the plan: final STATUS and LESSONS.md, `git mv` the folder to `docs/exec-plans/completed/`, update `docs/PLANS.md`.

Done when: no baseline file exists; every rule id has a green tripwire (or is recorded review-only); CA-23 adopted and green; knowledge base finalised and the docs check green; the plan in `completed/`.

## Don't repeat chat-v2

Each line cost chat-v2 a re-plan or a re-review.

- **Rules found late.** R5–R10 were review findings after "done", each a new plan addendum + tripwire. → All rules from `rules.md` are in force from step 2; audit against the full list before declaring done.
- **Service locator kept as a transition.** Plan-1 rebuilt `app.state` as `dependencies.py` + a type-only import trick; plan-2 deleted it. → Constructor DI straight away (step 4); no locator ever, even temporarily.
- **Async composition root specified by the plan.** Plan-2 wrote `async build()` "reproducing today's boot order exactly" — faithful to the old bug; R7 then R8 undid it. → Two-phase boot from the first wiring commit; do not port boot order, port the graph.
- **Nullable collaborators spread before the Null Object.** Plan-1's container had `generator: … | None` and `ReindexGame(expand=None)`; by R6, five sites + four container fields. → CA-13 tripwire from step 2; the first switchable feature gets a `NoX`.
- **Rules scoped to a subset, then widened.** R4 covered three ports via a file allow-list; widening found three more blind spots (sync methods, kw-only params, a whole file). → Scan directories; never file lists.
- **Error class in the provider module.** Repositories needing to catch it imported the driver transitively; two parallel agents hit the same wall. → Driver-free error module from the first provider.
- **Tripwire with a latent hole.** CA-14's guard collected only interface methods, not data members — a false positive waiting. → Assert guard-set contents; mutation-verify.
- **Integration-only helper drifted for three packets.** → CA-19 check, and run integration tests in the packet that changes a signature.
- **Name/file mismatch ignored for two refactors.** `IndexScheduler` in `index_sweep_coordinator.py` hid a timer in a use case. → Treat a class/file name mismatch as a survey finding.
- **Stale cached import check.** A cached `lint-imports` reported "kept" for a changed file. → Run import contracts with no cache in the suite.
- **Relocate vs split.** Moving the scheduler class whole would have broken CA-01 (a handler calls its policy half). → When a class straddles rings, split along the seam; move only the outer half.
- **"Pure" used as the test for domain.** The layer map said "domain = entities + rules (pure)", so 11 of 13 `domain/rules/` classes were one feature's pipeline, and that hid an NLP library in the core, an adapter importing policy, and lane names owned by an algorithm. → CA-20's question ("true without this service?") from step 1; no `rules/` grab-bag directory.
- **Deny-list for the core.** `lingua` passed a forbidden-modules contract nobody had updated. → CA-02 as an allow-list.
- **Timer parked at the infrastructure root.** The split-out sweep timer landed as `PeriodicSweepDriver` beside providers and repositories, where no import contract looked; two more modules hid there, one with a docstring explaining it sat there because providers may not import repositories. → Triggers go to `interfaces/<trigger>/` (CA-17); infrastructure holds only adapters (CA-22).
- **Placement lived only in a README.** Import contracts police the folders they name and nothing checked class names, so misplaced files kept landing green, and agents never read the README row. → A closed-world `placements` manifest (CA-23), an agent rules file at the service root, a design-first list in every packet, and an agent stop-gate so no turn ends red.
- **Interactors and policies shared a folder.** `use_cases/<feature>/` held both the verb-named entry points and the pure policies they compose, so its manifest row could only say "not an adapter" (R14). → Policies live in `use_cases/<feature>/policies/`; each dir's row carries a closed allow-list (interactor verbs, policy role nouns) widened only in review.
- **A tripwire's own escape hatch.** CA-17 exempted loops with a `break`; a packet agent widened the same hole in a project. → Tripwires flag the shape (waits on the clock), never "has a way out"; probe the closest evasion when rewriting one.
- **Project gate green ≠ kit audit green.** chat-v2's own gate (import-linter + placement test) accepted `infrastructure/write_behind/`; the kit's CA-22 rejected it two packets later, after more code sat on it. → Run the kit audit with the project's config after every packet; check design lists against the kit's placement rules, not only the project manifest.
- **Source package ignored by `.gitignore`.** `providers/build/` matched the root `.gitignore: build`; 860 tests were green while the file was absent from every checkout and the image. → Name packages after what they hold (`build_info`, not `build`); CA-24 from step 2.
- **Transaction handle in a port, invisible to the gate.** The TS kit's CA-02 skipped type-only imports, so `import type { ClientSession } from 'mongoose'` could enter a port green (gusi). → CA-02 counts type-only imports; the write set is the port method, the session stays in the adapter (CA-27).
- **Negated compound flipped instead of named.** `while not (stopping and queue.empty())` read as a puzzle, and the tempting De Morgan fix only moves it. → Extract a named predicate (`while not self._drained()`); CA-25.
- **Flag argument.** `decide(err, False)` hid half of a rule in its callers: both worked the flag out one line above the call, and a test's `False` said nothing without opening the function. → Pass what the flag was computed from, a named value, or split the function in two; CA-30.
- **Scaffolding tests.** One package of scenarios through the fully wired worker was 74% of the integration suite's time, and about 280 of 1,276 tests were tests of the fakes themselves: tests that helped while the code was written and could not fail on a logic mistake. → Write any test while implementing; at review, delete the ones that only show something was built or wired, the fakes' own tests and the fake-and-adapter agreement tests, in a commit of their own; CA-31.
- **A function's contract lived in its callers.** Reading what a method returned meant opening the dto, the port and a test; agents guessed and reviewers re-traced. → Every function's docstring ends with an `Example:` call (args + kwargs) and its sample return, doctest-run when pure; CA-26.
- **Second app bolted onto the first app's builder.** An operator CLI became `ContainerBuilder.forOperatorCli()` with override slots; five patches followed (legacy boot before the guard, a fake settings object, dead container fields, an import-time config parse that crashed `--help` outside the repo, builders importing each other). → One composition root per app behind one builder contract, shared wiring in feature factories, a real-process test from outside the repo; CA-29, `references/multiple-apps.md`.

## Process lessons

From a large refactor run as parallel packets (one orchestrator, many worker agents). Each holds
for any project; the plan's own LESSONS.md records the project-specific ones.

Worktrees and commits:

- **Staged-base worktrees, per-step patches.** A worker's index holds the validated base (the integration branch plus earlier steps not yet committed); the worker keeps its work unstaged and makes no git writes. The orchestrator extracts each step as a patch, stages it as the next base, combines a batch's patches in one worktree for the full suite, then replays the commits and diffs the result against the tree it tested.
- **Cumulative snapshots when sub-steps share files.** Sub-steps that all touch the composition root (or one handler, one DTO) cannot be split per file. The worker writes a cumulative snapshot per sub-step (binary diff against the index plus its untracked files); the orchestrator rebuilds a tree per snapshot and commits the diff between consecutive trees, one commit per sub-step.
- **Union-merge conflicts need verification.** Combining packets that edit the same fenced region auto-resolves, and duplicated lines surface only in the type-check, an inventory test or a scan for repeated added lines. Check every auto-merged file.
- **Worktrees on persistent storage; one test database per slot.** A host crash wiped `/tmp` and every worktree in it. Parallel packets never share a test database.
- **Generators that rewrite shared fixtures run only in the orchestrator**, at a docs commit; a worker that regenerates one conflicts with every other packet.

Scope and deletion:

- **Frozen behaviour, recorded findings.** Characterization tests pin current behaviour, oddities included; a red test is fixed in the source, never in the test. A security defect is recorded in `docs/SECURITY.md`, not fixed (§Ground rules).
- **No interactor or policy without a caller.** Logic whose only callers arrive in later packets stays in legacy until then; split a hub packet into its data half and its callers' packets.
- **Never prune a surviving legacy module.** While a caller outside the packet keeps a legacy service alive, its unused methods stay; delete only whole files with no non-test caller. A parity oracle stays on the live module while it survives.
- **Briefs name their deletions.** A generic rule ("do not prune") never cancels a deletion the brief names. An orchestrator correction sent to running workers is checked against the briefs' named items first: one that contradicted the packet rules, and its over-correction, each cost a revert.
- **Bridge, then fakes, for tests that mock legacy libraries.** A step may add a transitional type-only bridge so an unedited test stays green; a later step rewrites the mock onto the shared fakes and deletes the bridge once every assertion maps one to one. A test that pins the legacy mock's own subject keeps the bridge, tracked in the tech-debt tracker.
- **Legacy seams.** When legacy code a part has not moved yet must call a ring object, the composition root may hand it over through a module-level setter (`setUserCourseEnrolment(enrolment)`): a service locator with one writer (CA-09), tolerated only while that legacy module survives. Keep every setter in one installer (`bootstrap/legacy-seams`, `LegacySeams.install(container)`) that each entry point running legacy code calls right after `wire()`; record each seam in the tech-debt tracker with the part that deletes it; make `Container.start()` fail when a seam the app's legacy code reads is unset (CA-10), never the first request that reaches it. The seam goes in the change that moves its last legacy caller.
- **Closed allow-lists are a design review.** Before adding an interactor verb or policy noun, try mapping the case onto an existing one.

Guards and verification:

- **Guards follow code into the new rings: extend, never narrow.** When a call site moves from a legacy helper to a port, extend the guard to the port call and count it toward the guard's floor; lowering the floor narrows the guard.
- **Verify worker claims before relaying them**, against STATUS and the evidence (the diff, a test run, a core dump). Brief a suspected cause as a hypothesis and ask for the evidence that would falsify it.
- **Triage host instability before chasing teardown leaks.** A test-runner worker dying with SIGSEGV/SIGILL across runtime versions and kernels, while unrelated processes crash on the same host, is the host. After every full run, diff the executed test files against the test inventory and rerun the missing ones alone: a summary like "N passed (N+1)" hides an unrun file.
- **Check that a runtime pin took effect** (`<runtime> --version` in the worker's shell): a version-manager shim behind the system binary on `PATH` is silently ignored.
- **Briefs are agent-agnostic.** When one worker type is unavailable, another runs the same brief, gates and worktree rules.
