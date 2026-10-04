"""Thin pytest wrapper over `docs_check.py`: one test per docs check, so `pytest` keeps the
knowledge base complete, linked and fresh. Not an architecture rule (no CA id).
A project declares its generated docs in `Config.generators` (its own copy).
"""

from __future__ import annotations

import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent))
from docs_check import DOCS_CHECKS, Config, format_report  # noqa: E402

PROJECT_ROOT = Path(__file__).resolve().parents[2]
CONFIG = Config()


@pytest.mark.parametrize("name", list(DOCS_CHECKS))
def test_docs(name: str) -> None:
    findings = DOCS_CHECKS[name](PROJECT_ROOT, CONFIG)
    assert not findings, format_report(findings)
