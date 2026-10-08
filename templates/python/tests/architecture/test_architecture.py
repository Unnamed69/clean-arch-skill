"""Thin pytest wrapper over `arch_checks.py` — one test per rule id, so `pytest` alone (no
extra CLI invocation) is the primary enforcement surface (`references/enforcement-and-hooks.md`
§Where checks run: "the normal test suite").

CA-19 is the one exception: its tripwire is a type-check, not an AST/grep check, so it runs mypy
directly here rather than through `arch_checks.py` (which stays stdlib-only on purpose). CA-26's
companion (the pure Example blocks run) imports the project's modules, so it lives here too.
"""

from __future__ import annotations

import doctest
import importlib
import re
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent))
from arch_checks import (  # noqa: E402
    MECHANICAL_CHECKS,
    Ctx,
    apply_baseline,
    apply_exceptions,
    check_rp1_ring_registry,
    check_rp5_wiring_module,
    project_config,
)

PROJECT_ROOT = Path(__file__).resolve().parents[2]
CONFIG = project_config()  # defaults + this project's PROJECT_PLACEMENTS (CA-23)
CTX = Ctx(PROJECT_ROOT, CONFIG)


def _format(findings) -> str:
    return "\n".join(f"{f.rule_id} {f.path}:{f.line} {f.what} -- {f.fix}" for f in findings)


@pytest.mark.parametrize("rule_id", sorted(MECHANICAL_CHECKS))
def test_mechanical_rule(rule_id: str) -> None:
    findings = MECHANICAL_CHECKS[rule_id](CTX)
    if findings is None:
        pytest.skip(f"{rule_id} not adopted by this project (its opt-in Config field is empty)")
    kept, _stale = apply_exceptions(findings, CONFIG.arch_exceptions)
    new_violations, _resolved = apply_baseline(kept, PROJECT_ROOT / CONFIG.baseline_file)
    assert not new_violations, _format(new_violations)


def test_rp1_ring_registry() -> None:
    findings = check_rp1_ring_registry(CTX)
    assert not findings, _format(findings)


def test_rp3_no_stale_exceptions() -> None:
    all_findings = [f for fn in MECHANICAL_CHECKS.values() for f in (fn(CTX) or [])]
    _kept, stale = apply_exceptions(all_findings, CONFIG.arch_exceptions)
    assert not stale, _format(stale)


def test_rp4_baseline_only_shrinks() -> None:
    all_findings = [f for fn in MECHANICAL_CHECKS.values() for f in (fn(CTX) or [])]
    kept, _stale = apply_exceptions(all_findings, CONFIG.arch_exceptions)
    _new, resolved = apply_baseline(kept, PROJECT_ROOT / CONFIG.baseline_file)
    assert not resolved, _format(resolved)


def test_rp5_wiring_module_exists() -> None:
    findings = check_rp5_wiring_module(CTX)
    assert not findings, _format(findings)


# ---- CA-19 support-helpers-typechecked: needs mypy, so it is NOT one of MECHANICAL_CHECKS. ----

_SIGNATURE_DRIFT = re.compile(r"\[(call-arg|attr-defined)\]")


def _mypy() -> str:
    candidate = Path(sys.executable).parent / "mypy"
    return str(candidate) if candidate.exists() else (shutil.which("mypy") or "mypy")


def test_ca_19_test_support_helpers_match_the_signatures_they_call() -> None:
    """`tests/support/` is a blind spot for the unit suite: nothing there executes a builder that
    only integration tests call, so a constructor that gains a required parameter can leave a
    fake with the old arity broken for a long time. mypy sees it statically."""
    result = subprocess.run(
        [_mypy(), "tests/support/"], cwd=PROJECT_ROOT, capture_output=True, text=True, check=False
    )
    offenders = [
        line
        for line in result.stdout.splitlines()
        if line.startswith("tests/support/") and _SIGNATURE_DRIFT.search(line)
    ]
    assert not offenders, "\n".join(offenders)


# ---- CA-26 function-examples: the AST half is MECHANICAL_CHECKS["CA-26"]; this runs the examples. ----


def _source_modules() -> list[str]:
    """Dotted names of the hand-written modules CA-26 scans (generated dirs skipped)."""
    names = []
    for path in CTX.py_files():
        parts = path.relative_to(CTX.src_root).with_suffix("").parts
        if parts[-1] == "__init__":
            parts = parts[:-1]
        names.append(".".join([CONFIG.root_package, *parts]))
    return names


def test_ca_26_examples_run() -> None:
    """Every Example block not marked `# doctest: +SKIP` runs green, in-process (the same run as
    `pytest --doctest-modules app`)."""
    if not CONFIG.function_examples_check:
        pytest.skip("CA-26 switched off (Config.function_examples_check is false)")
    finder = doctest.DocTestFinder()
    runner = doctest.DocTestRunner(optionflags=doctest.ELLIPSIS | doctest.NORMALIZE_WHITESPACE)
    report: list[str] = []
    failed = 0
    for name in _source_modules():
        for test in finder.find(importlib.import_module(name)):
            failed += runner.run(test, out=report.append).failed
    assert failed == 0, "".join(report)
