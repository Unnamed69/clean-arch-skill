# Refactor playbook: vibe-coded → layered, DI'd, tripwired

Rules are cited by id from `references/rules.md`. Language mechanics from `lang/<lang>.md`.
Enforcement mechanics (ratchet baseline, registration points) from `references/enforcement-and-hooks.md`.

## Ground rules

- One commit per step (large steps: one commit per packet). Gate green at every commit: tests + linter + arch checks.
- A rule's tripwire lands in the same commit as the rule. No rule exists "by convention" for even one commit.
- Behaviour frozen throughout. Every deliberate deviation gets a numbered entry (D1, D2…) in the plan with where it shows.
- No shims that outlive their step. A delegate left for one commit is deleted in the next, and the plan says which.
- Every rule in `rules.md` is in scope from step 2. Do not scope a rule to "the Postgres ports first" or "the reported file only" — apply it to every instance, scanning directories.

## Packet-sized delegation

- Slice each step into packets one agent can finish: ≤~15 files, one concern, its own green gate.
- Brief per packet: rule ids in force, exact files, the gate command (the project's gate AND the kit audit with the project's config), the tripwire to add or tighten, the characterization tests that must stay green.
- Main session after every packet: read the diff, rerun the full gate itself (never trust the report alone), run integration tests when a constructor signature changed (CA-19), then brief the next packet.
- The full gate includes the kit audit (`lang/<lang>.md` audit CLI, `--config` = the project's config) after EVERY packet, not only the project's own gate. A placement the project gate accepts can still fail a kit rule: chat-v2 P1's `infrastructure/write_behind/` passed the repo gate and failed CA-22 two packets later (chat-v2 `28e44cd7`).
- Write large specs to files and pass the path; do not stream them as one giant tool payload.
- Every packet brief carries the same common-rules file: pure refactor, no test assertion weakened, the exact gate (only the project's real gate tools — an agent told to run a formatter the repo doesn't use reformats unrelated lines), no git writes, and **"if a tripwire fires and this packet doesn't cover it, STOP and report file, test and why — never edit the check"**. chat-v2: an agent exempted every `while True` with a `break` to get a move green, and reported it as "strictly more precise".
- Checkpoint between packets with `git add -A` (stage, don't commit): the next packet's work is then exactly the unstaged diff, and a rejected packet is `git checkout -- <files>` back to the checkpoint.
- Verify a "pure move" mechanically, not by reading: rename similarity in `git diff -M --cached`, or an AST comparison of every moved function against `HEAD` (chat-v2's 983-line builder split: 37 identical, 7 differing only by `self.`→`run.`).
- **Design first, code second (R13).** Every packet brief asks for a design list BEFORE any code. For each new file or class the list names: the path, the type name, its ring, and its placement row (the glob from the project's `placements` manifest / `docs/architecture.md` "Where does new code go"). A file that fits no row is written as "none fits → STOP", and the agent must not create it. The reviewer checks the list against the manifest, the naming rules AND the kit's placement rules (CA-22 allowed dirs, CA-17 trigger home), and code starts only after the list is approved. A new top-level infrastructure dir needs an RP-8 (mechanism dir) decision before code; a docstring justifying a file's location = reject. chat-v2: packets that went straight to code produced `PeriodicSweepDriver` at the infrastructure root and `RetrievalLogWriter` beside it, each with every gate green.
- **A firing tripwire is a STOP, never a narrowing.** The brief says: if any architecture check or placement test goes red, stop and report the file, the check and the output verbatim. Never edit, skip, exempt or widen the check or a placement row. The reviewer opens EVERY diff that touches a tripwire, the arch test config, the `placements` manifest or an exceptions/baseline file, and probes it on the original offender and the closest evasion before accepting it. Packet reports that call a narrowing "more precise" are exactly the ones to reject.
- Give every packet whose premise is a judgement call (where a parser belongs, whether a port changes) an investigate-first step 0 with an explicit STOP condition, and re-judge the premise yourself when the report lands. The orchestrator's packet can be the wrong one (chat-v2 P7 moved a schema reader into a generic adapter; rejected, re-homed beside the schema).

## Step 0 — freeze behaviour

1. List invariants from README/docstrings (error codes, "never raises", "no degraded mode", idempotency, wire payloads, ids/hashes).
2. Add characterization tests at the wire boundary (HTTP/CLI/queue): status codes, payload bytes, persisted identity values.
3. Record baseline numbers: test count, lint clean, eval metrics if any.

Done when: invariants list is in the plan; characterization tests green on the untouched code; baseline recorded.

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
4. Write `docs/architecture.md` (including "Where does new code go", mirroring the manifest) and the service-root agent rules file from `references/project-docs.md`, plus the one-line pointer in the repo-root `CLAUDE.md`/`AGENTS.md` when the service is nested.
5. Offer hook/CI/agent stop-gate install per `references/enforcement-and-hooks.md` §Install protocol.

Done when: no baseline file exists; every rule id has a green tripwire (or is recorded review-only); CA-23 adopted and green; project docs and agent rules file written.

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
- **Negated compound flipped instead of named.** `while not (stopping and queue.empty())` read as a puzzle, and the tempting De Morgan fix only moves it. → Extract a named predicate (`while not self._drained()`); CA-25.
