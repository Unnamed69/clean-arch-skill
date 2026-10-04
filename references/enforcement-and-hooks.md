# Enforcement, registration points, and hook install

How the rules in `references/rules.md` are checked, what (little) must be registered for a check to
see new code, and the protocol for installing any hook or CI job. Concrete commands per language:
`lang/<lang>.md` §Checks.

## Convention over registration

Every check discovers code by **ring directory** (a glob over `domain/`, `use_cases/`,
`use_cases/ports/`, `interfaces/`, `infrastructure/providers/`, `infrastructure/repositories/`,
`bootstrap/`, `utils/`), never by a per-file or per-class list.

- A new component inside an existing ring needs **zero config**: the next run scans it.
- Third-party restrictions are **allow-lists** per ring ("repositories import only stdlib +
  in-project modules + `<allowed list>`"), not a deny-list that must grow with every new SDK.
- Generated code is exempt by directory, not by file.
- Every scan asserts its glob matched ≥1 file, so a moved ring fails instead of passing empty.

## Registration points

The finite list of edits that DO touch check config. Every one fails LOUDLY when forgotten — none
leaves code silently unchecked.

| Id | Trigger | File to edit | What fails if you forget |
|---|---|---|---|
| RP-1 | New ring or new top-level package/dir under the source root | the ring registry (`ARCH_RINGS` in the arch test / layers contract config — path in `lang/<lang>.md`) | `test_every_top_level_package_is_a_registered_ring`: `unknown package '<x>' under <src>; register it as a ring in <file> (RP-1)` |
| RP-2 | A restricted ring (domain, use_cases, utils, repositories, interfaces) imports a third-party lib not on its allow-list | the per-ring allow-list in the same config, entry with reason comment | `ring '<r>' imports '<lib>' (not allowed); add it to <file> with a reason, or move the import to a provider (RP-2)` |
| RP-3 | A tolerated exception to a rule (e.g. a private per-call state class under CA-05, migration bookkeeping SQL under CA-18) | `ARCH_EXCEPTIONS` (one table: rule id, `path[:symbol]`, reason, owner) | the rule's tripwire fails as usual; a stale entry fails: `exception <rule> <path> matches nothing; delete it (RP-3)` |
| RP-4 | Refactor only: existing violations at ratchet start | `arch-baseline` file (generated, rule id + `path:symbol`, no line numbers) | a NEW violation fails; a FIXED violation still listed fails: `baseline entry resolved; remove it (RP-4)` — shrink-only |
| RP-5 | Wiring module renamed/moved (CA-15 scans it by path) | `WIRING_MODULE` constant in the arch test | `wiring module not found at <path>; update WIRING_MODULE (RP-5)` |
| RP-6 | New generated-code directory | `GENERATED_DIRS` in the arch test | hand-written-code checks fire on the generated files (loud, obvious) |
| RP-7 | A new KIND of file (no existing placement row fits), or a kind of file disappears (CA-23; only once the project has adopted a placement manifest) | the `placements` manifest in the arch test config, plus the matching row in `ARCHITECTURE.md` "Where does new code go" | `<file> matches no placement row` / `placement row <glob> matches no file` |
| RP-8 | A new tech-agnostic mechanism dir under `infrastructure/` (stdlib-only machinery composed by repositories, CA-22), or one moves/disappears | `mechanism_dirs` (TS `mechanismDirs`) in the arch test config; entry strictly under `infrastructure/`, disjoint from providers/repositories/generated/settings | forgotten: its files fail as loose modules (CA-22); stale: `mechanism dir <d> matches no source file`; invalid entry: fails naming the entry |

### Everywhere-allowed libraries (global RP-2)

A few generic libraries may be allowed in **every** ring, `utils` included, through one global
list (`thirdparty_allow_everywhere` in Python, `thirdpartyAllowEverywhere` in TypeScript,
`ThirdPartyAllowEverywhere` in Go) that is merged into each ring's own list by one helper every
third-party check (CA-02, CA-03, CA-07) goes through. A project config that replaces the per-ring
lists keeps it. A library qualifies only when it meets **all four** criteria:

1. **Pure:** no I/O, network, env or file reads, and no global mutable state on import.
2. **Vocabulary, not capability:** it shapes data (types, validation, immutable records); it does no work.
3. **Permanent:** you would not swap it during the project's life, so wrapping it costs more than the lock-in.
4. **Split siblings:** any I/O-doing part lives in a separate top-level module that stays restricted (`pydantic_settings` reads env, so it stays in providers under CA-08).

Keep the list to about three per language, each entry with a reason and an owner.

| Language | Default | Candidates that fit | Never (they do work or hold state) |
|---|---|---|---|
| Python | `pydantic`, `attrs`, `typing_extensions` | — | ORMs, HTTP clients, SDKs, web frameworks, settings loaders, loggers with global config |
| TypeScript | `zod` | — | same |
| Go | `github.com/google/uuid` | rarely needed beyond this; stdlib covers most types | same |

Nothing else is a registration point (RP-1…RP-8). If a proposed check would need a per-component edit, redesign
it to glob a ring directory instead. RP-8 is per mechanism dir, not per file. RP-7 is per KIND of file (a glob row), not per file. A new
component that fits an existing row needs no edit. No row fits → STOP and ask the user; never widen
a row to make a file pass. The one per-name edit is deliberate: the use-case rows carry closed
allow-lists (interactor verbs for `use_cases/<feature>/`, policy role nouns for
`use_cases/<feature>/policies/`, CA-23), so a genuinely new verb or role noun is added to its list in
review — never replaced by `\w+`.

## Where checks run

1. **Primary — the normal test suite.** Arch tests live in the unit suite (`tests/unit/test_architecture.*` or the lang equivalent). No hook needed; `<test command>` alone goes red. Import contracts run with no cache. The docs check (`lang/<lang>.md` §Docs check) runs there too; it is not a CA rule, and its one config edit, declaring a generated doc, fails loudly when forgotten.
2. **Optional — pre-commit hook.** Runs the arch tests only (fast, seconds). Opt-in.
3. **Optional — CI job.** Runs the full audit (arch tests + import contracts + type-check of support helpers + generator diff). Opt-in.
4. **Optional — agent stop-gate** (only where the agent supports hooks: Claude Code `Stop`/`SubagentStop` in `.claude/settings.json`). The agent cannot end a turn, and a subagent cannot hand back, while the arch gate is red. Otherwise an agent can finish with checks red or never run. Same protocol below; mechanics in §Agent stop-gate. Agents without hooks: skip this option.

## Install protocol (every mode, every hook/CI job)

Never auto-install. In order:

1. Fill in and show the user the warning block below, verbatim apart from the `<…>` fields.
2. Ask the user to choose (Claude Code: `AskUserQuestion`, multi-select; other agents: ask in chat): "Install pre-commit hook", "Install CI job", "Install agent stop-gate (Claude Code Stop/SubagentStop hook)", "Skip — tests only". Offer the stop-gate only when the agent is Claude Code. Stop and wait for the answer.
3. Install exactly what was chosen. Nothing when skipped. The stop-gate follows §Agent stop-gate step by step.
4. Record the decision (choice, date, files written, uninstall command) in the project's `ARCHITECTURE.md` §Enforcement decisions.

Done when: the decision row exists in `ARCHITECTURE.md`, and — if something was installed — one run of it passed (for the stop-gate: the green and the red hand-test below).

### Warning block (show verbatim)

```
ARCHITECTURE CHECK INSTALL — please read before approving

What will be installed:
  <pre-commit: .git/hooks/pre-commit | .pre-commit-config.yaml entry | lefthook/husky entry>
  <CI: .github/workflows/architecture.yml | .gitlab-ci.yml job>
  <agent stop-gate: <service>/scripts/arch-gate.sh + Stop/SubagentStop entries merged into .claude/settings.json>
What it runs:
  <exact command, e.g. uv run pytest tests/unit/test_architecture.py -q>
How long:
  <measured seconds on this repo>  (pre-commit runs on every commit;
  the stop-gate runs every time the agent tries to finish while <service> has changes — a red
  gate blocks the agent until it is green or you interrupt)

You will need to edit check config ONLY at these registration points:
  RP-1 new ring / top-level package      -> <ring registry file>
  RP-2 third-party lib in a restricted ring -> <allow-list file>
  RP-3 tolerated exception (reason+owner) -> <exceptions file>
  RP-4 ratchet baseline (refactor only, shrink-only) -> <baseline file>
  RP-5 wiring module moved               -> <arch test file>
  RP-6 new generated-code directory      -> <arch test file>
  RP-7 new kind of file (placement row)  -> <arch test file> placements + ARCHITECTURE.md
  RP-8 new mechanism dir (infrastructure/<m>/) -> <arch test config> mechanism_dirs
A new component inside an existing ring needs NO config.
Forgetting a registration point fails the check loudly with the file to edit.

Bypass once:   git commit --no-verify     (CI still runs if installed)
Uninstall:     <rm .git/hooks/pre-commit | remove the entry from <config> | delete <workflow file> |
                remove the Stop/SubagentStop entries from .claude/settings.json + rm <service>/scripts/arch-gate.sh>
The same checks always run in the normal test suite regardless of this choice.
```

## Agent stop-gate

Why: R13. In chat-v2, agents ended turns (and subagents handed back packets) with the arch checks
red or never run, and the misplacements went unnoticed until a later review. A `Stop`/`SubagentStop`
hook that exits 2 makes Claude Code refuse the stop and feed the hook's stderr back to the agent.

Template: `templates/hooks/arch-gate.sh` (language-agnostic) and
`templates/hooks/claude-settings.snippet.json`. How the script behaves:

- **Quiet no-op** (exit 0) unless the service dir has uncommitted or untracked changes matching `WATCH_REGEX`. Other work in the repo pays nothing.
- It resolves the service dir and repo root from the script's own location, never from the cwd.
- **Red** → a summary, the rerun command, "fix the code, not the check / STOP and report", and the last 40 lines of output, all to stderr; exit 2.
- `stop_hook_active` is read and printed but **never bypasses** the gate. The loop ends when the gate is green or the user interrupts.

Install steps (only after the user chose it in §Install protocol):

1. Copy `templates/hooks/arch-gate.sh` to `<service>/scripts/arch-gate.sh` and `chmod +x` it. Set the three variables at the top from `lang/<lang>.md` §Hook commands: `SERVICE_DIR_FROM_SCRIPT` (`..`), `GATE_CMD` (the arch test command, fail-fast) and `WATCH_REGEX` (the kit's source and config files).
2. **Merge, never overwrite**, `.claude/settings.json` at the REPO root (the project dir Claude Code opens). If the file exists, add the two entries from the snippet to the existing `hooks.Stop` / `hooks.SubagentStop` arrays and keep every other key and hook. In the command, replace `<service>` with the service path relative to the repo root, or drop the `/<service>` segment when the service is the repo root. Keep `"$CLAUDE_PROJECT_DIR"` quoted.
3. **Check that the settings file can be committed:** `git check-ignore -v .claude/settings.json`. If it prints a match, the file is ignored and the gate would exist only on this machine. Tell the user which `.gitignore` line matches. Propose replacing a `/.claude/` rule with `/.claude/*` plus `!/.claude/settings.json` (chat-v2's `.gitignore` ignored `/.claude/` and made the gate uncommittable). Apply the change only when the user says yes. If they say no, record in `ARCHITECTURE.md` that the gate is local-only.
4. `bash -n <service>/scripts/arch-gate.sh`.
5. Hand-test all three cases, with the hook JSON on stdin as Claude Code sends it:
   - **No-op:** clean tree → `echo '{}' | <service>/scripts/arch-gate.sh; echo $?` prints `0`, no output.
   - **Red:** add an untracked probe that breaks a rule (the init mutation from `lang/<lang>.md`, or a file no placement row matches) → exit `2`, and stderr names the rule and `file:line`. Run it again with `{"stop_hook_active": true}` → still `2`.
   - **Green:** delete the probe, touch a watched file → exit `0`.
6. Record the decision row (files: the script and `.claude/settings.json`; uninstall: remove the two entries and the script). Tell the user to start a new Claude Code session so the hook loads; `/hooks` lists it.

**Project-owned tripwires.** When the project keeps its own arch tests/import contracts (chat-v2: import-linter + `test_module_placement.py`) instead of running the kit checks as its arch test, `GATE_CMD` is the project's gate and does NOT include the kit audit. A committed hook cannot rely on a machine-local path (`~/.claude/skills/…`), so the kit audit stays **orchestrator-run** (after every packet, `references/refactor-playbook.md` §Packet-sized delegation) — unless the kit's checks file is vendored at a repo-relative path; then chain it into `GATE_CMD` (`<project gate> && <vendored audit> --root . --config <config>`). Record which in `ARCHITECTURE.md`. Such an adopter sees `N/A CA-23` from the audit when its manifest lives in its own test; expected.
