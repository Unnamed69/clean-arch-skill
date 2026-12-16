"""CA-18 scope: only a package that can run SQL is judged. Every module of a directory in which
some module imports a library that runs SQL text (`Config.sql_driver_imports`) or a module under
a generated dir fails on a literal that starts with SQL; the same literal in a package that
imports neither passes."""

from __future__ import annotations

import shutil
import subprocess
import sys
from pathlib import Path

import pytest

REPO_ROOT = Path(__file__).resolve().parents[2]
ARCH_DIR = REPO_ROOT / "templates" / "python" / "tests" / "architecture"
FIXTURES = Path(__file__).resolve().parent / "fixtures"

sys.path.insert(0, str(ARCH_DIR))
from arch_checks import Config, Ctx, check_ca_18  # noqa: E402

# One literal per line, lines 3 to 6 of a file built by `_source`: three statements, and prose
# that only starts with an SQL word.
LITERALS = """STATEMENT = "UPDATE ticket_link SET state = 1"
QUERY = "select 1"
CTE = "with x as (select 1) select 1"
MESSAGE = "update the ticket failed"
"""
EVERY = [3, 4, 5, 6]
STATEMENTS = "app/infrastructure/providers/statements.py"


def _source(import_line: str) -> str:
    return import_line + "\n\n" + LITERALS


def _config(**overrides: object) -> Config:
    return Config(queries_dir="queries", generated_dirs=["infrastructure/sqlc"], **overrides)


def _repo(tmp_path: Path, files: dict[str, str]) -> Path:
    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    for rel, source in files.items():
        path = root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(source, encoding="utf-8")
    return root


def _lines(root: Path, config: Config) -> list[int]:
    findings = check_ca_18(Ctx(root, config))
    assert findings is not None
    assert {f.rule_id for f in findings} <= {"CA-18"}
    return sorted(f.line for f in findings)


@pytest.mark.parametrize(
    ("import_line", "want"),
    [
        ("import sqlite3", EVERY),
        ("import psycopg.rows", EVERY),
        ("from sqlalchemy import text", EVERY),
        ("from sqlalchemy.ext.asyncio import AsyncSession", EVERY),
        ("from app.infrastructure.sqlc import queries", EVERY),
        ("from app.infrastructure.sqlc.queries import Querier", EVERY),
        ("from ..sqlc import queries", EVERY),
        ("from typing import TYPE_CHECKING\nif TYPE_CHECKING: import asyncpg", [4, 5, 6, 7]),
        ("VALUE = 0", []),
        ("import json", []),
        ("import psycopgx", []),
        ("import sqlite3x.dbapi", []),
        ("import other.sqlite3", []),
        ("from vendor import psycopg", []),
        ("from app.infrastructure.sqlcx import queries", []),
    ],
)
def test_ca18_judges_only_files_that_can_run_sql(tmp_path: Path, import_line: str, want: list[int]) -> None:
    root = _repo(tmp_path, {STATEMENTS: _source(import_line)})
    assert _lines(root, _config()) == want


def test_ca18_driver_list_comes_from_the_config(tmp_path: Path) -> None:
    """A project's own database library is named in `sql_driver_imports`; an empty list leaves
    only the generated dirs."""
    root = _repo(tmp_path, {STATEMENTS: _source("from warehouse.client import Session")})
    assert _lines(root, _config()) == []
    assert _lines(root, _config(sql_driver_imports=["warehouse"])) == EVERY

    root = _repo(tmp_path / "second", {STATEMENTS: _source("import sqlite3")})
    assert _lines(root, _config(sql_driver_imports=[])) == []


def test_ca18_judges_every_module_of_a_package_that_reaches_the_database(tmp_path: Path) -> None:
    """The package is judged as a whole: a module calls the methods of a handle built next door
    without importing the handle's library. The same literals in another package pass."""
    sibling = "app/infrastructure/providers/postgres/statements.py"
    root = _repo(
        tmp_path,
        {
            "app/infrastructure/providers/postgres/pool.py": "import sqlite3\n",
            sibling: _source("VALUE = 0"),
            "app/infrastructure/providers/postgres/rows/statements.py": _source("VALUE = 0"),
            "app/infrastructure/providers/mytool/codes.py": _source("VALUE = 0"),
        },
    )
    findings = check_ca_18(Ctx(root, _config()))
    assert findings is not None
    assert sorted((f.path, f.line) for f in findings) == [(sibling, line) for line in EVERY]


def test_ca18_driver_list_is_read_from_the_cli_config(tmp_path: Path) -> None:
    """A project names its libraries with the key `sql_driver_imports` of its `--config` file."""
    root = _repo(tmp_path, {STATEMENTS: _source("from warehouse.client import Session")})
    config = tmp_path / "arch.json"
    config.write_text('{"queries_dir": "queries", "sql_driver_imports": ["warehouse"]}', encoding="utf-8")
    cli = [sys.executable, str(ARCH_DIR / "arch_checks.py"), "--root", str(root), "--format", "json"]
    listed = subprocess.run([*cli, "--config", str(config)], capture_output=True, text=True, check=False)
    assert listed.returncode == 1
    assert listed.stdout.count('"CA-18"') == len(EVERY)

    config.write_text('{"queries_dir": "queries"}', encoding="utf-8")
    default = subprocess.run([*cli, "--config", str(config)], capture_output=True, text=True, check=False)
    assert '"CA-18"' not in default.stdout


def test_ca18_stays_not_applicable_without_a_queries_dir(tmp_path: Path) -> None:
    root = _repo(tmp_path, {STATEMENTS: _source("import sqlite3")})
    assert check_ca_18(Ctx(root, Config(generated_dirs=["infrastructure/sqlc"]))) is None
