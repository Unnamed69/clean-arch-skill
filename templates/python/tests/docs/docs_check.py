"""Docs check: the repository knowledge base (AGENTS.md map + docs/ system of record) is complete,
linked and fresh. Separate from the architecture checks: no CA id, no ratchet. Layout and fill-in
templates: the clean-arch skill, `references/project-docs.md`. Content drift (a doc that no longer
matches the code) is the doc-gardening pass, not this check.

    python3 tests/docs/docs_check.py --root <repo> [--config <json>] [--format text|json]

Stdlib only. Exit 1 on any finding; every finding carries its remediation in `fix`. Mirrors
`templates/typescript/tests/docs/docs-check.ts` and `templates/go/tools/docscheck/`.
"""

from __future__ import annotations

import argparse
import dataclasses
import json
import posixpath
import re
import subprocess
import sys
from collections.abc import Callable
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any
from urllib.parse import unquote


@dataclass(frozen=True, slots=True)
class Generator:
    """A generated doc: `command` (run by a shell from the repo root) prints its exact content."""

    doc: str
    command: str


@dataclass(frozen=True)
class Config:
    """Every path is relative to the repo (or service) root."""

    agents_file: str = "AGENTS.md"
    agents_max_lines: int = 150
    # AGENTS.md must link these: agents enter the knowledge base through the map.
    agents_links: tuple[str, ...] = ("docs/README.md", "ARCHITECTURE.md")
    required_files: tuple[str, ...] = (
        "AGENTS.md",
        "CLAUDE.md",
        "ARCHITECTURE.md",
        "docs/README.md",
        "docs/design-docs/index.md",
        "docs/design-docs/core-beliefs.md",
        "docs/exec-plans/tech-debt-tracker.md",
        "docs/generated/README.md",
        "docs/product-specs/index.md",
        "docs/references/index.md",
        "docs/PLANS.md",
        "docs/QUALITY_SCORE.md",
        "docs/RELIABILITY.md",
        "docs/SECURITY.md",
    )
    # Git does not track empty dirs: each needs a file (a `.gitkeep` at least).
    required_dirs: tuple[str, ...] = ("docs/exec-plans/active", "docs/exec-plans/completed")
    docs_dir: str = "docs"
    # Root of reachability: every docs/**/*.md is reachable from it through relative links.
    docs_index: str = "docs/README.md"
    # Link-checked besides docs/**.
    link_checked_files: tuple[str, ...] = ("AGENTS.md", "CLAUDE.md", "ARCHITECTURE.md")
    # Frozen pre-existing docs: exempt from the link check; reachable only through
    # `<legacy_dir>/index.md`, which must list every file in it. "" = none.
    legacy_dir: str = "docs/legacy"
    generated_dir: str = "docs/generated"
    generators: tuple[Generator, ...] = field(default_factory=tuple)


@dataclass(frozen=True, slots=True)
class Finding:
    check: str
    path: str
    line: int
    what: str
    fix: str


@dataclass(frozen=True, slots=True)
class Link:
    target: str
    line: int


# ---- markdown links ----------------------------------------------------------------------------

_FENCE = re.compile(r"^ {0,3}(`{3,}|~{3,})")
# A backtick run closed by the next run of the same length, non-empty content.
_CODE_SPAN = re.compile(r"(?<!`)(`+)(?!`).+?(?<!`)\1(?!`)")
_INLINE_LINK = re.compile(
    r"!?\[(?:[^\[\]]|\[[^\]]*\])*\]\(\s*(?:<([^>]*)>|([^)\s]+))(?:\s+(?:\"[^\"]*\"|'[^']*'))?\s*\)"
)
_REFERENCE_DEF = re.compile(r"^ {0,3}\[[^\]]+\]:\s*(?:<([^>]*)>|(\S+))")
_SCHEME = re.compile(r"^[A-Za-z][A-Za-z0-9+.-]*:")


def markdown_links(text: str) -> list[Link]:
    """Inline links, images and reference definitions outside fenced code and code spans."""
    links: list[Link] = []
    fence: str | None = None
    for number, raw in enumerate(text.splitlines(), start=1):
        match = _FENCE.match(raw)
        marker = match.group(1) if match else None
        if fence is not None:
            if marker is not None and marker[0] == fence[0] and len(marker) >= len(fence):
                fence = None
            continue
        if marker is not None:
            fence = marker
            continue
        line = _CODE_SPAN.sub(lambda m: " " * len(m.group(0)), raw)
        for m in _INLINE_LINK.finditer(line):
            links.append(Link(m.group(1) if m.group(1) is not None else m.group(2), number))
        ref = _REFERENCE_DEF.match(line)
        if ref:
            links.append(Link(ref.group(1) if ref.group(1) is not None else ref.group(2), number))
    return links


def local_target(target: str) -> str | None:
    """The repo path a link points at, or None for a URL, a bare anchor or an empty target."""
    t = target.strip()
    if not t or t.startswith(("#", "//")) or _SCHEME.match(t):
        return None
    bare = re.sub(r"[?#].*$", "", t)
    return unquote(bare) if bare else None


# ---- filesystem helpers ------------------------------------------------------------------------


def _rel(root: Path, path: Path) -> str:
    return Path(posixpath.relpath(path.as_posix(), root.as_posix())).as_posix()


def _is_under(path: Path, directory: Path) -> bool:
    return path == directory or directory in path.parents


def _walk(directory: Path) -> list[Path]:
    """Every file under `directory`, sorted; dot entries skipped."""
    if not directory.is_dir():
        return []
    out: list[Path] = []
    for entry in sorted(directory.iterdir()):
        if entry.name.startswith("."):
            continue
        if entry.is_dir():
            out += _walk(entry)
        elif entry.is_file():
            out.append(entry)
    return sorted(out)


def _walk_markdown(directory: Path) -> list[Path]:
    return [f for f in _walk(directory) if f.suffix == ".md"]


def _canonical(path: Path) -> Path:
    """A link to a directory stands for its index.md (else README.md)."""
    if path.is_dir():
        for name in ("index.md", "README.md"):
            if (path / name).is_file():
                return path / name
    return path


def _resolve(root: Path, from_file: Path, target: str) -> Path:
    joined = root / target.lstrip("/") if target.startswith("/") else from_file.parent / target
    return Path(posixpath.normpath(joined.as_posix()))


def _linked_paths(root: Path, file: Path) -> set[Path]:
    """Canonical paths of the local links in `file`."""
    out: set[Path] = set()
    for link in markdown_links(file.read_text(encoding="utf-8")):
        t = local_target(link.target)
        if t is not None:
            out.add(_canonical(_resolve(root, file, t)))
    return out


# ---- checks ------------------------------------------------------------------------------------


def check_required(root: Path, cfg: Config) -> list[Finding]:
    out: list[Finding] = []
    for f in cfg.required_files:
        if not (root / f).is_file():
            out.append(
                Finding(
                    "required",
                    f,
                    0,
                    f"missing required file `{f}`",
                    "write it from its fill-in template (clean-arch skill, references/project-docs.md) "
                    "and link it from its index",
                )
            )
    for d in cfg.required_dirs:
        if not (root / d).is_dir():
            out.append(
                Finding(
                    "required",
                    d,
                    0,
                    f"missing required directory `{d}/`",
                    "create it with an empty `.gitkeep` inside (git does not track empty directories)",
                )
            )
    return out


def check_agents_size(root: Path, cfg: Config) -> list[Finding]:
    path = root / cfg.agents_file
    if not path.is_file():
        return []
    lines = len(path.read_text(encoding="utf-8").splitlines())
    if lines <= cfg.agents_max_lines:
        return []
    return [
        Finding(
            "agents-size",
            cfg.agents_file,
            cfg.agents_max_lines + 1,
            f"{cfg.agents_file} has {lines} lines (cap {cfg.agents_max_lines})",
            f"{cfg.agents_file} is a map, not a manual: move the detail into the doc under {cfg.docs_dir}/ "
            "that owns it and link it (aim for ~100 lines)",
        )
    ]


def check_reachable(root: Path, cfg: Config) -> list[Finding]:
    out: list[Finding] = []
    agents = root / cfg.agents_file
    if agents.is_file():
        linked = _linked_paths(root, agents)
        for want in cfg.agents_links:
            if root / want not in linked:
                out.append(
                    Finding(
                        "reachable",
                        cfg.agents_file,
                        0,
                        f"{cfg.agents_file} does not link `{want}`",
                        f"add a markdown link to it (`[{want}]({want})`): agents enter the knowledge base "
                        f"through {cfg.agents_file}",
                    )
                )

    index = root / cfg.docs_index
    if not index.is_file():
        return out  # reported by `required`
    docs = root / cfg.docs_dir
    legacy = root / cfg.legacy_dir if cfg.legacy_dir else None
    legacy_index = legacy / "index.md" if legacy is not None else None

    def frozen(path: Path) -> bool:
        return legacy is not None and _is_under(path, legacy) and path != legacy_index

    reached = {index}
    queue = [index]
    while queue:
        current = queue.pop(0)
        if frozen(current):
            continue  # a frozen doc's own links are not followed
        for path in _linked_paths(root, current):
            if path in reached or path.suffix != ".md" or not path.is_file() or not _is_under(path, docs):
                continue
            reached.add(path)
            queue.append(path)

    legacy_exists = legacy is not None and legacy.is_dir()
    legacy_indexed = legacy_exists and legacy_index is not None and legacy_index.is_file()
    if legacy_exists and not legacy_indexed:
        out.append(
            Finding(
                "reachable",
                f"{cfg.legacy_dir}/index.md",
                0,
                f"frozen legacy folder `{cfg.legacy_dir}/` has no index.md",
                f"write {cfg.legacy_dir}/index.md listing every file in the folder "
                f"(references/project-docs.md) and link it from {cfg.docs_index}",
            )
        )
    listed = _linked_paths(root, legacy_index) if legacy_indexed and legacy_index is not None else set()

    for f in _walk_markdown(docs):
        rel = _rel(root, f)
        if frozen(f):
            if legacy_indexed and f not in listed:
                out.append(
                    Finding(
                        "reachable",
                        rel,
                        0,
                        f"legacy doc `{rel}` is not listed in `{cfg.legacy_dir}/index.md`",
                        f"add a row linking it to {cfg.legacy_dir}/index.md: the frozen folder is reachable "
                        "only through its index",
                    )
                )
            continue
        if f not in reached:
            out.append(
                Finding(
                    "reachable",
                    rel,
                    0,
                    f"orphan doc: `{rel}` is not reachable from `{cfg.docs_index}`",
                    f"link it from its folder's index.md/README.md (or from {cfg.docs_index}); "
                    "a doc no index reaches is a doc no agent reads",
                )
            )
    return out


def check_links(root: Path, cfg: Config) -> list[Finding]:
    legacy = root / cfg.legacy_dir if cfg.legacy_dir else None
    legacy_index = legacy / "index.md" if legacy is not None else None
    files = [root / f for f in cfg.link_checked_files if (root / f).is_file()]
    for f in _walk_markdown(root / cfg.docs_dir):
        if legacy is not None and _is_under(f, legacy) and f != legacy_index:
            continue  # frozen
        if f not in files:
            files.append(f)
    out: list[Finding] = []
    for file in files:
        for link in markdown_links(file.read_text(encoding="utf-8")):
            t = local_target(link.target)
            if t is None:
                continue
            path = _resolve(root, file, t)
            if path.exists():
                continue
            out.append(
                Finding(
                    "links",
                    _rel(root, file),
                    link.line,
                    f"broken link `{link.target}` (no `{_rel(root, path)}`)",
                    "point it at an existing path, relative to the linking file, or drop it; "
                    "after moving a doc, update every link to it",
                )
            )
    return out


def _tail(text: str) -> str:
    return " | ".join(text.strip().splitlines()[-5:])


def _generate(root: Path, command: str) -> tuple[str | None, str]:
    """(stdout, "") when the generator exits 0; else (None, "exit <code>: <why>")."""
    try:
        run = subprocess.run(
            command, shell=True, cwd=root, capture_output=True, encoding="utf-8", timeout=120, check=False
        )
    except (OSError, subprocess.TimeoutExpired) as exc:
        return None, f"exit none: {exc}"
    if run.returncode != 0:
        return None, f"exit {run.returncode}: {_tail(run.stderr)}"
    return run.stdout, ""


def check_generated(root: Path, cfg: Config) -> list[Finding]:
    out: list[Finding] = []
    declared: set[str] = set()
    for g in cfg.generators:
        doc = posixpath.normpath(g.doc)
        declared.add(doc)
        regenerate = f"`{g.command} > {doc}`"
        if not (root / doc).is_file():
            out.append(
                Finding(
                    "generated",
                    doc,
                    0,
                    f"generated doc `{doc}` is missing",
                    f"generate it ({regenerate}) and list it in {cfg.generated_dir}/README.md",
                )
            )
            continue
        stdout, why = _generate(root, g.command)
        if stdout is None:
            out.append(
                Finding(
                    "generated",
                    doc,
                    0,
                    f"generator for `{doc}` failed ({why})",
                    f"fix `{g.command}` so it prints the doc on stdout and exits 0, then regenerate",
                )
            )
            continue
        if (root / doc).read_text(encoding="utf-8") == stdout:
            continue
        out.append(
            Finding(
                "generated",
                doc,
                0,
                f"`{doc}` is stale: it differs from the output of `{g.command}`",
                f"regenerate it ({regenerate}) and commit it with the change that made it stale; "
                "never edit a generated doc by hand",
            )
        )
    generated = root / cfg.generated_dir
    for f in _walk(generated):
        rel = _rel(root, f)
        if f == generated / "README.md" or rel in declared:
            continue
        out.append(
            Finding(
                "generated",
                rel,
                0,
                f"`{rel}` has no generator",
                "declare it in the docs check config `generators` (doc + a command printing it), "
                f"or move a hand-written doc out of {cfg.generated_dir}/",
            )
        )
    return out


# The docs checks, in report order.
DOCS_CHECKS: dict[str, Callable[[Path, Config], list[Finding]]] = {
    "required": check_required,
    "agents-size": check_agents_size,
    "reachable": check_reachable,
    "links": check_links,
    "generated": check_generated,
}


def run_docs_checks(root: Path, cfg: Config | None = None) -> list[Finding]:
    cfg = cfg or Config()
    return [f for check in DOCS_CHECKS.values() for f in check(root, cfg)]


def format_report(findings: list[Finding]) -> str:
    lines: list[str] = []
    for f in findings:
        lines += [f"FAIL  docs {f.check}  {f.path}:{f.line}", f"      what: {f.what}", f"      fix:  {f.fix}"]
    lines.append(f"docs check: {len(findings)} finding(s)")
    return "\n".join(lines)


def load_config(path: Path) -> Config:
    """Config overrides from JSON (same field names; `generators` as [{doc, command}])."""
    raw = json.loads(path.read_text(encoding="utf-8"))
    values: dict[str, Any] = {k: tuple(v) if isinstance(v, list) else v for k, v in raw.items()}
    if "generators" in raw:
        values["generators"] = tuple(Generator(g["doc"], g["command"]) for g in raw["generators"])
    return dataclasses.replace(Config(), **values)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", required=True, type=Path)
    parser.add_argument("--config", type=Path)
    parser.add_argument("--format", choices=("text", "json"), default="text")
    args = parser.parse_args(argv)
    cfg = load_config(args.config) if args.config else Config()
    findings = run_docs_checks(args.root.resolve(), cfg)
    if args.format == "json":
        print(json.dumps([dataclasses.asdict(f) for f in findings], indent=2))
    else:
        print(format_report(findings))
    return 1 if findings else 0


if __name__ == "__main__":
    sys.exit(main())
