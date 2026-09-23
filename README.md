# clean-arch

Personal Claude Code skill: Clean Architecture + constructor DI + mechanical tripwires for
Python, TypeScript and Go. Modes: `init`, `refactor`, `audit`. Entry point for the agent: `SKILL.md`.

## Install on a machine

```sh
git clone https://github.com/Unnamed69/clean-arch-skill.git ~/.claude/skills/clean-arch
cd ~/.claude/skills/clean-arch/selftest/typescript && npm install   # TS checker's fallback `typescript` copy
```

Start a new Claude Code session; `/clean-arch` (or asking for an architecture audit/scaffold) loads it.

Update later: `git -C ~/.claude/skills/clean-arch pull`.

## Requirements
- Python kit: `python3` ≥ 3.12 (checks are stdlib-only); `uv` for the template project.
- TypeScript kit: Node ≥ 24 (runs `.ts` via built-in type stripping); `typescript@^5.9` (TS 7 hides the compiler API).
- Go kit: Go ≥ 1.22 (stdlib-only checker).

## Verify after editing a kit
```sh
uv run --with pytest pytest selftest/python -q
(cd selftest/typescript && npx vitest run)
(cd selftest/go && go test ./...)
```
