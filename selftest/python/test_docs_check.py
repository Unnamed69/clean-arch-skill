"""Self-test for `templates/python/tests/docs/docs_check.py` (the docs check; no CA id).

The clean fixture is the template's own knowledge base (`templates/python/{AGENTS.md, CLAUDE.md,
ARCHITECTURE.md, docs/}`); every failure mode runs on a temp copy of it with one planted change.
Mirrors `selftest/typescript/docs-check.test.ts` and `selftest/go/docs_check_test.go`.
"""

from __future__ import annotations

import dataclasses
import json
import shutil
import subprocess
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]  # .../clean-arch
TEMPLATE = REPO_ROOT / "templates" / "python"
DOCS_DIR = TEMPLATE / "tests" / "docs"
KNOWLEDGE_BASE = ("AGENTS.md", "CLAUDE.md", "ARCHITECTURE.md", "docs")

sys.path.insert(0, str(DOCS_DIR))
from docs_check import (  # noqa: E402
    Config,
    Finding,
    Generator,
    check_agents_size,
    check_generated,
    check_links,
    check_reachable,
    check_required,
    markdown_links,
    run_docs_checks,
)

CFG = Config()


def kb(tmp_path: Path, plant: dict[str, str | None] | None = None) -> Path:
    """A temp copy of the template's knowledge base; `plant` writes files (None deletes one)."""
    root = tmp_path / "kb"
    for entry in KNOWLEDGE_BASE:
        src = TEMPLATE / entry
        if src.is_dir():
            shutil.copytree(src, root / entry)
        else:
            root.mkdir(parents=True, exist_ok=True)
            shutil.copy(src, root / entry)
    for rel, body in (plant or {}).items():
        path = root / rel
        if body is None:
            if path.is_dir():
                shutil.rmtree(path)
            else:
                path.unlink(missing_ok=True)
            continue
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(body, encoding="utf-8")
    return root


def append(root: Path, rel: str, text: str) -> None:
    with (root / rel).open("a", encoding="utf-8") as f:
        f.write(text)


def view(findings: list[Finding]) -> list[tuple[str, str, int]]:
    return [(f.check, f.path, f.line) for f in findings]


def test_the_template_knowledge_base_passes_every_docs_check() -> None:
    found = run_docs_checks(TEMPLATE, CFG)
    assert found == [], found


# ---- required ----


def test_missing_required_file_points_at_its_template(tmp_path: Path) -> None:
    found = check_required(kb(tmp_path, {"docs/SECURITY.md": None}), CFG)
    assert view(found) == [("required", "docs/SECURITY.md", 0)]
    assert "references/project-docs.md" in found[0].fix


def test_missing_required_directory_asks_for_a_gitkeep(tmp_path: Path) -> None:
    found = check_required(kb(tmp_path, {"docs/exec-plans/completed": None}), CFG)
    assert view(found) == [("required", "docs/exec-plans/completed", 0)]
    assert ".gitkeep" in found[0].fix


# ---- agents-size ----


def test_agents_md_150_lines_pass_151_fail(tmp_path: Path) -> None:
    assert check_agents_size(kb(tmp_path / "a", {"AGENTS.md": "x\n" * 150}), CFG) == []
    found = check_agents_size(kb(tmp_path / "b", {"AGENTS.md": "x\n" * 151}), CFG)
    assert view(found) == [("agents-size", "AGENTS.md", 151)]
    assert found[0].what == "AGENTS.md has 151 lines (cap 150)"
    assert "map, not a manual" in found[0].fix


# ---- reachable ----


def test_unlinked_doc_is_an_orphan_until_its_index_links_it(tmp_path: Path) -> None:
    root = kb(tmp_path, {"docs/design-docs/orphan.md": "# Orphan\n"})
    found = check_reachable(root, CFG)
    assert view(found) == [("reachable", "docs/design-docs/orphan.md", 0)]
    assert "index.md" in found[0].fix
    append(root, "docs/design-docs/index.md", "\n[orphan](orphan.md)\n")
    assert check_reachable(root, CFG) == []


def test_reachability_is_transitive_and_a_directory_link_means_its_index(tmp_path: Path) -> None:
    root = kb(
        tmp_path,
        {
            "docs/exec-plans/active/p/plan.md": "# P\n[status](STATUS.md)\n",
            "docs/exec-plans/active/p/STATUS.md": "# S\n[brief](packets/a.md)\n",
            "docs/exec-plans/active/p/packets/a.md": "# A\n",
            "docs/notes/index.md": "# Notes\n[b](b.md)\n",
            "docs/notes/b.md": "# B\n",
        },
    )
    append(root, "docs/PLANS.md", "\n[p](exec-plans/active/p/plan.md)\n")
    append(root, "docs/README.md", "\n[notes](notes/)\n")
    assert check_reachable(root, CFG) == []
    (root / "docs/exec-plans/active/p/STATUS.md").write_text("# S\n", encoding="utf-8")
    assert view(check_reachable(root, CFG)) == [("reachable", "docs/exec-plans/active/p/packets/a.md", 0)]


def test_agents_md_must_link_the_index_and_architecture(tmp_path: Path) -> None:
    found = check_reachable(kb(tmp_path, {"AGENTS.md": "# map\n[arch](ARCHITECTURE.md)\n"}), CFG)
    assert view(found) == [("reachable", "AGENTS.md", 0)]
    assert "docs/README.md" in found[0].what


# ---- frozen legacy folder ----


def _legacy(tmp_path: Path) -> Path:
    root = kb(
        tmp_path,
        {
            "docs/legacy/index.md": "# Legacy\n[old](OLD.md)\n",
            "docs/legacy/OLD.md": "# Old\n[gone](../../nowhere.md)\n",
        },
    )
    append(root, "docs/README.md", "\n[legacy](legacy/index.md)\n")
    return root


def test_legacy_folder_is_reachable_through_its_index_and_exempt_from_links(tmp_path: Path) -> None:
    root = _legacy(tmp_path)
    assert check_reachable(root, CFG) == []
    assert check_links(root, CFG) == []


def test_legacy_doc_missing_from_its_index_fails(tmp_path: Path) -> None:
    root = _legacy(tmp_path)
    (root / "docs/legacy/NEW.md").write_text("# New\n", encoding="utf-8")
    found = check_reachable(root, CFG)
    assert view(found) == [("reachable", "docs/legacy/NEW.md", 0)]
    assert "docs/legacy/index.md" in found[0].what


def test_legacy_index_is_link_checked(tmp_path: Path) -> None:
    root = _legacy(tmp_path)
    append(root, "docs/legacy/index.md", "[gone](GONE.md)\n")
    assert view(check_links(root, CFG)) == [("links", "docs/legacy/index.md", 3)]


def test_legacy_folder_without_an_index_fails_once(tmp_path: Path) -> None:
    root = kb(tmp_path, {"docs/legacy/OLD.md": "# Old\n"})
    assert view(check_reachable(root, CFG)) == [("reachable", "docs/legacy/index.md", 0)]


def test_legacy_index_nobody_links_is_an_orphan(tmp_path: Path) -> None:
    plant: dict[str, str | None] = {
        "docs/legacy/index.md": "# Legacy\n[old](OLD.md)\n",
        "docs/legacy/OLD.md": "# Old\n",
    }
    root = kb(tmp_path, plant)
    assert view(check_reachable(root, CFG)) == [("reachable", "docs/legacy/index.md", 0)]


# ---- links ----

NOTES = "\n".join(
    [
        "# Notes",
        "[ok](index.md) [anchor](#x) [url](https://example.com) [mail](mailto:a@b.c) [dir](../generated/)",
        "`[code](missing-in-code.md)` and ``a ` [x](missing-in-double.md) ``",
        "```md",
        "[fenced](missing-in-fence.md)",
        "```",
        '[broken](missing.md "title") [ok with anchor](index.md#top)',
        "[ref]: ./gone.md",
        "![img](img/missing.png)",
        "",
    ]
)


def test_links_fire_on_each_broken_target_and_skip_code_urls_anchors(tmp_path: Path) -> None:
    root = kb(tmp_path, {"docs/references/notes.md": NOTES})
    append(root, "docs/references/index.md", "\n[notes](notes.md)\n")
    found = check_links(root, CFG)
    assert view(found) == [
        ("links", "docs/references/notes.md", 7),
        ("links", "docs/references/notes.md", 8),
        ("links", "docs/references/notes.md", 9),
    ]
    assert found[0].what == "broken link `missing.md` (no `docs/references/missing.md`)"


def test_links_cover_claude_md_and_architecture_md(tmp_path: Path) -> None:
    root = kb(tmp_path)
    append(root, "CLAUDE.md", "[gone](docs/gone.md)\n")
    append(root, "ARCHITECTURE.md", "[gone](docs/gone.md)\n")
    assert [(c, p) for c, p, _ in view(check_links(root, CFG))] == [
        ("links", "CLAUDE.md"),
        ("links", "ARCHITECTURE.md"),
    ]


def test_markdown_links_keeps_inline_links_images_and_reference_definitions() -> None:
    assert [(link.target, link.line) for link in markdown_links(NOTES)] == [
        ("index.md", 2),
        ("#x", 2),
        ("https://example.com", 2),
        ("mailto:a@b.c", 2),
        ("../generated/", 2),
        ("missing.md", 7),
        ("index.md#top", 7),
        ("./gone.md", 8),
        ("img/missing.png", 9),
    ]


# ---- generated ----


def _with_generator(command: str) -> Config:
    return dataclasses.replace(CFG, generators=(Generator("docs/generated/schema.md", command),))


def _generated(tmp_path: Path, body: str | None) -> Path:
    return kb(tmp_path, {"docs/generated/schema.md": body})


def test_generated_doc_equal_to_its_output_passes(tmp_path: Path) -> None:
    assert check_generated(_generated(tmp_path, "v1\n"), _with_generator("printf 'v1\\n'")) == []


def test_stale_generated_doc_fails_with_the_regenerate_command(tmp_path: Path) -> None:
    found = check_generated(_generated(tmp_path, "v0\n"), _with_generator("printf 'v1\\n'"))
    assert view(found) == [("generated", "docs/generated/schema.md", 0)]
    assert "is stale" in found[0].what
    assert "printf 'v1\\n' > docs/generated/schema.md" in found[0].fix


def test_failing_generator_reports_exit_code_and_stderr(tmp_path: Path) -> None:
    found = check_generated(_generated(tmp_path, "v1\n"), _with_generator("echo boom >&2; exit 3"))
    assert view(found) == [("generated", "docs/generated/schema.md", 0)]
    assert found[0].what == "generator for `docs/generated/schema.md` failed (exit 3: boom)"


def test_declared_generated_doc_missing_fails(tmp_path: Path) -> None:
    found = check_generated(_generated(tmp_path, None), _with_generator("printf 'v1\\n'"))
    assert found[0].what == "generated doc `docs/generated/schema.md` is missing"


def test_undeclared_file_under_generated_fails(tmp_path: Path) -> None:
    found = check_generated(_generated(tmp_path, "v1\n"), CFG)
    assert view(found) == [("generated", "docs/generated/schema.md", 0)]
    assert "has no generator" in found[0].what


# ---- CLI ----


def _cli(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(DOCS_DIR / "docs_check.py"), *args], capture_output=True, text=True, check=False
    )


def test_cli_exit_codes_and_report_shape(tmp_path: Path) -> None:
    assert _cli("--root", str(TEMPLATE)).returncode == 0
    red = _cli("--root", str(kb(tmp_path, {"docs/SECURITY.md": None})))
    assert red.returncode == 1
    assert "FAIL  docs required  docs/SECURITY.md:0" in red.stdout
    assert "      fix:  " in red.stdout


def test_cli_json_format_and_config(tmp_path: Path) -> None:
    root = _generated(tmp_path, "v0\n")
    config = root / "docs-config.json"
    config.write_text(
        json.dumps({"generators": [{"doc": "docs/generated/schema.md", "command": "printf 'v1\\n'"}]}),
        encoding="utf-8",
    )
    run = _cli("--root", str(root), "--config", str(config), "--format", "json")
    assert run.returncode == 1
    assert [f["check"] for f in json.loads(run.stdout)] == ["reachable", "generated"]
