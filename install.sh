#!/usr/bin/env bash
# Link this clone into every agent's personal skills folder, then install the TS checker's fallback
# `typescript`. Idempotent: re-run after moving the clone. Never overwrites a real directory.
#   ~/.claude/skills  Claude Code (OpenCode also reads it)
#   ~/.agents/skills  Codex (OpenCode also reads it; it lists a skill found in both places once)
set -euo pipefail

SRC="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
NAME="clean-arch"

for dir in "$HOME/.claude/skills" "$HOME/.agents/skills"; do
  dest="$dir/$NAME"
  mkdir -p "$dir"
  if [ -e "$dest" ] && [ "$(cd "$dest" && pwd -P)" = "$SRC" ]; then
    echo "ok       $dest (already this clone)"
  elif [ -L "$dest" ]; then
    ln -sfn "$SRC" "$dest" && echo "relinked $dest -> $SRC"
  elif [ -e "$dest" ]; then
    echo "SKIPPED  $dest exists and is not a symlink; move it away and re-run" >&2
  else
    ln -s "$SRC" "$dest" && echo "linked   $dest -> $SRC"
  fi
done

if command -v npm >/dev/null 2>&1; then
  (cd "$SRC/selftest/typescript" && npm install --silent) && echo "ok       typescript fallback installed"
else
  echo "note     npm not found: the TS audit will only work on repos that have their own typescript" >&2
fi
