# clean-arch

An agent skill that brings a codebase to **Clean Architecture with constructor DI**, and keeps it
there with **tripwires**: architecture tests that fail naming `file:line` when a rule breaks.
Python, TypeScript and Go.

| Mode | Use it when | What you get |
|---|---|---|
| `init` | starting a new project or service | a small layered template (domain → use cases + ports → interfaces / infrastructure → composition root) and its knowledge base (`AGENTS.md` map, `CLAUDE.md` rules, `ARCHITECTURE.md`, `docs/`), arch tests and docs check green from the first commit |
| `refactor` | turning a vibe-coded repo into that shape | a step-by-step playbook: freeze behaviour first, a shrink-only list of existing violations so tests stay green on day 1, one commit per step; the plan lives in `docs/exec-plans/`, pre-existing docs are frozen in `docs/legacy/` |
| `audit` | checking any repo, layered or not | findings as `FAIL` / `REVIEW`, each with rule id, `file:line` and a suggested fix; repos with no layers get a smell scan instead; the docs check reports knowledge-base gaps |

The 31 rules (`CA-01`…`CA-31`) are in `references/rules.md`. Each comes from a real incident in the
refactors that produced this skill, except CA-26 (function examples), CA-30 (no flag
arguments) and CA-31 (no scaffolding tests once a change is finished), user requests
(`references/rules.md` §Provenance).

The rules cover the **core source only**: Python `app/`, TypeScript `src/`, Go `internal/`. A tool
outside it that needs no use case or domain rule of the core (a schema migrator such as
`cmd/migrate`, a code generator, a one-off script) is an outsider. It calls its libraries directly
and gets no port, interactor, provider, composition root or placement row. An outsider that starts
repeating a rule the core holds has become an app: the rule moves into the core. The test and the
smells are in `references/rules.md` §Scope.

The knowledge base follows the harness layout: `AGENTS.md` is a short map (≤150 lines), `docs/` is the
system of record (design docs, exec plans with progress and decision logs, a tech-debt tracker,
product specs, quality, reliability and security docs), and a **docs check** in the test suite fails
on a missing required file, an orphan doc, a broken relative link, an oversized `AGENTS.md` or a
stale generated doc. Templates: `references/project-docs.md`. A doc-gardening prompt
(`templates/commands/doc-gardening.md`) finds docs that drifted from the code.

---

## Requirements

| For | Needs |
|---|---|
| Python kit | `python3` ≥ 3.12 (the checker is stdlib-only); `uv` to run the template project |
| TypeScript kit | Node ≥ 24 (runs `.ts` directly); `typescript@^5.9` or `>=7.1` (template pins `7.1.0-beta`; 7.0.x is not supported) |
| Go kit | Go ≥ 1.22 (stdlib-only checker) |
| Install | `git`, plus access to this private repo: `gh auth login` or an SSH key on GitHub |

You only need the toolchain for the languages you work in.

---

## Install

### Quick install (all agents)

```sh
gh auth login                      # once per machine; the repo is private
git clone https://github.com/Unnamed69/clean-arch-skill.git ~/.agents/skills/clean-arch
~/.agents/skills/clean-arch/install.sh
```

`install.sh` links the clone into every agent's personal skills folder, then installs the
TypeScript checker's fallback `typescript`. It is safe to re-run and never overwrites a real
folder. One clone serves every agent, so a `git pull` updates all of them.

| Folder | Read by |
|---|---|
| `~/.claude/skills/clean-arch` | Claude Code, OpenCode |
| `~/.agents/skills/clean-arch` | Codex, OpenCode |

OpenCode reads both folders but lists a skill found in both only once (checked with
`opencode debug skill`, OpenCode 1.18).

To use only one agent, follow its section below instead.

### Claude Code

```sh
git clone https://github.com/Unnamed69/clean-arch-skill.git ~/.claude/skills/clean-arch
(cd ~/.claude/skills/clean-arch/selftest/typescript && npm install)
```

Start a **new** session; the skill is listed as `clean-arch`.

- For a single repo only, clone it into `<repo>/.claude/skills/clean-arch` instead.
- Hooks: Claude Code is the one agent where the skill can offer an agent hook (via `settings.json`). It always shows a warning and asks first.

### Codex (CLI, IDE extension, ChatGPT desktop app)

```sh
git clone https://github.com/Unnamed69/clean-arch-skill.git ~/.agents/skills/clean-arch
(cd ~/.agents/skills/clean-arch/selftest/typescript && npm install)
```

- Codex picks up new skills automatically. If it doesn't appear, restart Codex.
- Check it's loaded: run `/skills`.
- For a single repo only, clone it into `<repo>/.agents/skills/clean-arch`.
- Some older guides use `~/.codex/skills`; the current docs use `~/.agents/skills`.
- To switch it off without deleting it, add this to `~/.codex/config.toml`:
  ```toml
  [[skills.config]]
  path = "/Users/<you>/.agents/skills/clean-arch/SKILL.md"
  enabled = false
  ```

These steps follow the [Codex skills docs](https://learn.chatgpt.com/docs/build-skills). They
haven't been tested with Codex itself, because it isn't installed on the machine that built this
skill.

### OpenCode

OpenCode reads `~/.claude/skills` and `~/.agents/skills`, so either install above already works.
To keep it in OpenCode's own folder:

```sh
git clone https://github.com/Unnamed69/clean-arch-skill.git ~/.config/opencode/skills/clean-arch
(cd ~/.config/opencode/skills/clean-arch/selftest/typescript && npm install)
```

- Check it's loaded: `opencode debug skill | grep '"name": "clean-arch"'`.
- The folder must be named exactly `clean-arch`, because OpenCode requires a skill's folder name to match its `name`.
- If an agent's permissions deny skills, allow it in `opencode.json`: `{"permission": {"skill": {"clean-arch": "allow"}}}`.

### Other agents

Any agent that follows the [Agent Skills standard](https://agentskills.io) (a folder with a
`SKILL.md` that has `name` and `description`) can load it from its skills folder.

For an agent with no skill support, add this line to the repo's `AGENTS.md`:

```md
For architecture work (scaffold, refactor, audit), read and follow ~/.agents/skills/clean-arch/SKILL.md.
```

---

## Use

Name the mode and the target. The agent detects the language, reads the matching `lang/<lang>.md`
file, and follows the steps in `SKILL.md`.

| Agent | Invoke explicitly | Implicit |
|---|---|---|
| Claude Code | `/clean-arch audit this repo` | "audit this repo for architecture violations" |
| Codex | `$clean-arch audit this repo` (or pick it from `/skills`) | same wording |
| OpenCode | "use the clean-arch skill to audit this repo" | same wording (the agent calls `skill({name: "clean-arch"})`) |

Example prompts:

```text
/clean-arch init a new Go service called billing in ./services/billing
/clean-arch refactor ./chat-service toward clean architecture — plan only, no edits yet
/clean-arch audit ./backend and rank findings by severity
```

For a large refactor, ask for the plan first. The playbook splits the work into packets small
enough for one agent run each, with a review after every packet.

### Run the checks without an agent

Each kit has one checks file. It is the project's arch test, the standalone audit, and the smell
scan all in one. Point it at any repo:

```sh
S=~/.agents/skills/clean-arch      # or wherever you cloned it
python3 $S/templates/python/tests/architecture/arch_checks.py --root path/to/py-repo
node    $S/templates/typescript/tests/architecture/arch-checks.ts --root path/to/ts-repo
(cd $S/templates/go && go run ./tools/archcheck --root /abs/path/to/go-repo)
```

- Flags: `--format json` for machine-readable output; `--config <file.json>` when a repo's layout or allowed libraries differ from the defaults (see `lang/<lang>.md`); `--write-baseline` to start a refactor.
- Generated code under `infrastructure/` (sqlc, protobuf, …) must be declared in `generated_dirs`, or CA-22 flags it as a loose module: e.g. `{"generated_dirs": ["infrastructure/sqlc"]}`.
- CA-18 judges only the packages that can run SQL: a directory in which some file imports a library that runs SQL text, or generated code. Each kit ships a default list (`lang/<lang>.md`); a project's config replaces it, so keep the defaults in use: e.g. Go `{"sql_driver_imports": ["database/sql", "github.com/go-sql-driver/mysql"]}` (Python `sql_driver_imports`, TS `sqlDriverImports`).
- Tech-agnostic machinery (a write-behind buffer, a batcher) goes in a dir declared in `mechanism_dirs` (TS `mechanismDirs`, RP-8): e.g. `{"mechanism_dirs": ["infrastructure/write_behind"]}`. Entries must sit strictly under `infrastructure/`, disjoint from providers/repositories/generated/settings. Mechanisms are stdlib-only (plus the everywhere list) and composed by repositories only. CA-22 then fails any first-party import there outside `utils/`, a third-party import off the everywhere list, a provider importing a mechanism, and a declared dir that matches no file.
- CA-23 (placement manifest) reports `N/A` until a repo declares `placements` in its config. The Python template ships its own manifest, and it applies when `--root` is that project itself. An adopter that enforces its manifest in its own test (e.g. `tests/unit/test_module_placement.py`) sees `N/A CA-23` from the audit; expected.
- Python kit: CA-26 (every function's docstring ends with an `Example:` call and its return) is on by default, so a repo that has not adopted it fails per function; pass `{"function_examples_check": false}` to skip it (`N/A CA-26`).
- CA-30 (no function takes a boolean parameter) is on by default in all three kits, so a repo that has not adopted it fails per boolean parameter; pass `{"flag_argument_check": false}` (TS `flagArgumentCheck`) to skip it (`N/A CA-30`).
- Exit code 1 means at least one `FAIL`.
- After `init`, the same checks run inside the project's normal test suite.

The docs check runs the same way (no CA id; `--config` overrides its layout or declares generated docs):

```sh
python3 $S/templates/python/tests/docs/docs_check.py --root path/to/repo
node    $S/templates/typescript/tests/docs/docs-check.ts --root path/to/repo
(cd $S/templates/go && go run ./tools/docscheck --root /abs/path/to/repo)
```

### Hooks and CI

Checks run in the test suite by default. A pre-commit hook, a CI job or an agent stop-gate (a Claude
Code `Stop`/`SubagentStop` hook that won't let the agent finish while the checks are red) is **opt-in**:
the skill shows a warning first (what gets installed, what it runs, how long it takes, how to bypass
or uninstall), asks you, and records the decision in `ARCHITECTURE.md`.

Adding a component inside an existing layer needs **no** config change, as long as an existing placement row fits it (and, for a use case, its verb or role noun is already on the row's closed allow-list: interactors verb-first in `use_cases/<feature>/`, pure policies by role noun in `use_cases/<feature>/policies/`). Only eight things require a
config edit (a new layer, a new allowed library, a documented exception, a new kind of file, a new mechanism dir, and so on). They are
listed in `references/enforcement-and-hooks.md`, and forgetting one fails loudly with the file to
edit.

---

## Update, edit, uninstall

```sh
git -C ~/.agents/skills/clean-arch pull                      # update (all agents)
git -C ~/.agents/skills/clean-arch commit -am "…" && git -C ~/.agents/skills/clean-arch push   # after editing
```

After editing a kit, run its self-tests:

```sh
cd ~/.agents/skills/clean-arch
uv run --with pytest pytest selftest/python -q
(cd selftest/typescript && npx vitest run)
(cd selftest/go && go test ./...)
```

Uninstall: delete the clone and the links.

```sh
rm ~/.claude/skills/clean-arch ~/.agents/skills/clean-arch   # the links
rm -rf <clone dir>                                           # the clone
```

---

## Layout

```
SKILL.md                     entry point: the three modes and their steps
references/rules.md          the rules CA-01…CA-31 (the only place each rule is defined) and their scope: the core source only
references/refactor-playbook.md
references/multiple-apps.md  adding a second app (CLI, worker, Lambda): one composition root each; first decide it is an app, not an outsider tool
references/enforcement-and-hooks.md   registration points RP-1…RP-8, hook + agent stop-gate install protocol
references/project-docs.md   the knowledge-base layout and the templates the skill writes into a project
lang/{python,typescript,go}.md        per language: folders, idioms, checks, docs check, commands
templates/{python,typescript,go}/     what `init` copies: code (incl. the `utils/saga` runner, CA-28), arch checks, docs check, example knowledge base
templates/hooks/             language-agnostic agent stop-gate script + settings.json snippet
templates/commands/          doc-gardening prompt (a Claude Code slash command, or a prompt for any agent)
selftest/{python,typescript,go}/      the skill's own tests; never copied into projects
install.sh                   links the clone into each agent's skills folder
```

## Troubleshooting

| Symptom | Fix |
|---|---|
| The skill doesn't show up | Start a new session / restart the agent. Check the file is named `SKILL.md` (capitals) and the folder is named `clean-arch`. |
| `git clone` fails with 404 / permission denied | The repo is private: run `gh auth login` (or add an SSH key) with an account that can see it. |
| The TS audit errors out loading `typescript` | Run `npm install` in `selftest/typescript`, or install `typescript@^5.9` or `>=7.1` in the audited repo. TypeScript 7.0.x is not supported (its API is only under `typescript/unstable/*`). |
| `install.sh` prints `SKIPPED … not a symlink` | There is a real folder at that path, e.g. an older copy. Move it away and re-run. |
| An audit flags a generic library (CA-02 / CA-03 / CA-07) you consider harmless | If it meets the four criteria in `references/enforcement-and-hooks.md` §Everywhere-allowed libraries, add it to the everywhere list (defaults: Python `pydantic` `attrs` `typing_extensions`; TS `zod`; Go `github.com/google/uuid`). Otherwise allow it for one layer only via `--config` `thirdparty_allow` (RP-2), with a reason and an owner. |
