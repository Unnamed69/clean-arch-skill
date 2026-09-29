#!/usr/bin/env bash
# Claude Code Stop/SubagentStop hook: the agent may not finish while the architecture gate is red.
#
# Quiet no-op (exit 0) unless the service dir has uncommitted or untracked changes to files matching
# WATCH_REGEX — work elsewhere in the repo pays nothing. Otherwise runs GATE_CMD from the service
# dir; on failure prints a summary + the output tail to STDERR and exits 2, which Claude Code feeds
# back to the agent and refuses the stop.
#
# `stop_hook_active` (true when the agent is already continuing because of a Stop hook) does NOT
# bypass the gate: a red gate keeps blocking until it is green or the user interrupts.
#
# Installed by the clean-arch skill (`references/enforcement-and-hooks.md` §Agent stop-gate).
# The installer sets the three variables below from `lang/<lang>.md` §Hook commands.
set -euo pipefail

# ---- set by the installer ------------------------------------------------------------------
# Service dir, relative to THIS script's directory (script at <service>/scripts/ -> "..").
SERVICE_DIR_FROM_SCRIPT=".."
# The arch gate, run from the service dir. Must exit non-zero when red. Project with its own
# tripwires: its gate here; chain the kit audit only if the kit is vendored at a repo-relative
# path (never ~/.claude/...) — otherwise the orchestrator runs the audit after every packet.
GATE_CMD="uv run pytest tests/architecture -q -x --tb=short"
# Changed paths (repo-root relative) that make the gate run. Extended regex.
WATCH_REGEX='(\.py|/pyproject\.toml|/clean-arch\.json)$'
# ---------------------------------------------------------------------------------------------

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
service_dir="$(cd "$script_dir/$SERVICE_DIR_FROM_SCRIPT" && pwd)"
repo_root="$(git -C "$service_dir" rev-parse --show-toplevel)"
service_rel="${service_dir#"$repo_root"}"
service_rel="${service_rel#/}"
[ -n "$service_rel" ] || service_rel="."

# Hook JSON on stdin (absent when run by hand). Read only to report it; it never bypasses.
hook_input=""
if [ ! -t 0 ]; then
  hook_input="$(cat || true)"
fi
stop_hook_active="false"
if [ -n "$hook_input" ]; then
  if command -v jq >/dev/null 2>&1; then
    stop_hook_active="$(printf '%s' "$hook_input" | jq -r '.stop_hook_active // false' 2>/dev/null || echo false)"
  else
    stop_hook_active="$(printf '%s' "$hook_input" | python3 -c 'import json,sys
try: print(str(json.load(sys.stdin).get("stop_hook_active", False)).lower())
except Exception: print("false")' 2>/dev/null || echo false)"
  fi
fi

# Tracked changes (staged or not) AND untracked files under the service dir; renames keep the new path.
changed="$(git -C "$repo_root" status --porcelain --untracked-files=all -- "$service_rel" \
  | sed -E 's/^.. //; s/.* -> //; s/^"//; s/"$//' \
  | grep -E "$WATCH_REGEX" || true)"
if [ -z "$changed" ]; then
  exit 0
fi

log="$(mktemp -t arch-gate.XXXXXX)"
trap '/bin/rm -f "$log"' EXIT

if ! (cd "$service_dir" && bash -c "$GATE_CMD") >"$log" 2>&1; then
  {
    echo "Architecture gate is RED (stop_hook_active=$stop_hook_active) — you may not finish."
    echo "Failed: (cd $service_rel && $GATE_CMD)"
    echo "Fix the code, not the check: never narrow, skip or exempt a check, never widen a placement row."
    echo "If the fix is unclear, or no placement row fits, STOP and report this output verbatim to the user."
    echo "--- output tail ---"
    tail -n 40 "$log"
  } >&2
  exit 2
fi
exit 0
