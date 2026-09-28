"""Self-test for `templates/python/tests/architecture/arch_checks.py`.

Not copied into projects (`SKILL.md` deliverable list, item 4) — this is the skill's OWN test
suite proving the checks tool is correct before it ever reaches a project.

One tiny fixture per mechanical rule + per meta-check lives in `fixtures/<name>/app/...`. Each
fixture is the shared boilerplate (every ring populated with an inert file, so RP-1's
"ring matched no files" and RP-5's "wiring module missing" never fire as NOISE) plus exactly one
injected violation — so asserting the exact rule-id set a fixture produces is a real isolation
proof, not a coincidence of what else happened to be in the tree.

`fixtures/clean_ok/` and the template itself (`templates/python/`) are the negative control: zero
findings.
"""

from __future__ import annotations

import subprocess
import sys
from pathlib import Path

import pytest

REPO_ROOT = Path(__file__).resolve().parents[2]  # .../clean-arch
ARCH_DIR = REPO_ROOT / "templates" / "python" / "tests" / "architecture"
FIXTURES = Path(__file__).resolve().parent / "fixtures"

sys.path.insert(0, str(ARCH_DIR))
from arch_checks import (  # noqa: E402
    MECHANICAL_CHECKS,
    Config,
    Ctx,
    Finding,
    _has_any_ring,
    _smell_scan,
    apply_baseline,
    apply_exceptions,
    check_rp1_ring_registry,
    check_rp5_wiring_module,
)


def run_all(root: Path, config: Config | None = None) -> list[Finding]:
    config = config or Config()
    ctx = Ctx(root, config)
    findings: list[Finding] = []
    for fn in MECHANICAL_CHECKS.values():
        result = fn(ctx)
        if result:
            findings += result
    findings += check_rp1_ring_registry(ctx)
    findings += check_rp5_wiring_module(ctx)
    kept, stale = apply_exceptions(findings, config.arch_exceptions)
    new, resolved = apply_baseline(kept, root / config.baseline_file)
    return new + stale + resolved


def rule_ids(findings: list[Finding]) -> set[str]:
    return {f.rule_id for f in findings}


# ---- one fixture per mechanical rule: exactly that rule id, nothing else ----

MECHANICAL_FIXTURES = {
    "ca01_dependency_rule": "CA-01",
    "ca03_utils_bottom": "CA-03",
    "ca05_no_constructor": "CA-05",
    "ca06_free_function": "CA-06",
    "ca09_service_locator": "CA-09",
    "ca10_import_guard": "CA-10",
    "ca11_tuple_port": "CA-11",
    "ca12_getattr_fallback": "CA-12",
    "ca13_nullable_collaborator": "CA-13",
    "ca15_wiring_await": "CA-15",
    "ca16_handler_imports_port": "CA-16",
    "ca17_while_true": "CA-17",
    "ca17_daemon_break_on_stop_flag": "CA-17",
    "ca21_adapter_imports_policy": "CA-21",
    "ca22_loose_infrastructure_module": "CA-22",
}


@pytest.mark.parametrize("fixture_name,expected_rule", sorted(MECHANICAL_FIXTURES.items()))
def test_fixture_yields_exactly_its_rule(fixture_name: str, expected_rule: str) -> None:
    found = run_all(FIXTURES / fixture_name)
    assert rule_ids(found) == {expected_rule}, (
        f"expected only {expected_rule}, got {[(f.rule_id, f.path, f.line) for f in found]}"
    )


def test_clean_fixture_yields_nothing() -> None:
    assert run_all(FIXTURES / "clean_ok") == []


def test_ca21_violation_names_file_and_line() -> None:
    """Mutation-verify shape (rules.md Tripwire hygiene): the CA-21 fixture must fail naming the
    exact offending `file:line`, not just the rule id."""
    found = run_all(FIXTURES / "ca21_adapter_imports_policy")
    assert len(found) == 1
    finding = found[0]
    assert finding.rule_id == "CA-21"
    assert finding.path.endswith("app/infrastructure/repositories/bad_repository.py")
    assert finding.line == 4  # the `from app.use_cases.policy import GreetingPolicy` line


def test_ca22_violation_names_the_loose_module() -> None:
    found = run_all(FIXTURES / "ca22_loose_infrastructure_module")
    assert [(f.rule_id, f.path.split("app/", 1)[1]) for f in found] == [
        ("CA-22", "infrastructure/sweep_timer.py")
    ]


def test_ca22_allows_settings_generated_code_and_triggers_in_interfaces(tmp_path: Path) -> None:
    """The legal homes CA-22 names beside providers/repositories: the settings module, a
    registered generated dir (RP-6), the ring's package init — and a trigger moved out to
    `interfaces/scheduling/` is simply not CA-22's business."""
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    infra = root / "app" / "infrastructure"
    (infra / "__init__.py").write_text("")
    (infra / "settings.py").write_text("class Settings:\n    def __init__(self) -> None:\n        self.x = 1\n")
    (infra / "sqlc").mkdir()
    (infra / "sqlc" / "queries.py").write_text("def generated_query() -> None:\n    return None\n")
    timer = root / "app" / "interfaces" / "scheduling" / "sweep_timer.py"
    timer.parent.mkdir(parents=True)
    timer.write_text("class SweepTimer:\n    def __init__(self) -> None:\n        self._interval_s = 60.0\n")
    assert run_all(root, Config(generated_dirs=["infrastructure/sqlc"])) == []
    # the same generated file NOT registered as generated is a loose module (and a free function)
    assert "CA-22" in rule_ids(run_all(root))


def test_ring_discovery_scans_nested_feature_folders(tmp_path: Path) -> None:
    """Packet item 4: feature subfolders (`use_cases/<feature>/`) must be recognised as the
    use_cases ring through the existing directory glob — proven by seeding a violation two levels
    deep under a feature folder and asserting it is still caught, not silently skipped."""
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    nested = root / "app" / "use_cases" / "greetings" / "sub"
    nested.mkdir(parents=True, exist_ok=True)
    (nested / "bad.py").write_text(
        "def free_helper(x: int) -> int:  # nested CA-06 violation\n    return x\n"
    )
    found = run_all(root)
    assert rule_ids(found) == {"CA-06"}


def test_the_template_itself_yields_nothing() -> None:
    """The clean fixture required by the packet brief: the template project this skill ships is
    itself the positive proof that a from-scratch `init` starts with zero findings."""
    template_root = REPO_ROOT / "templates" / "python"
    findings = run_all(template_root)
    assert findings == [], [(f.rule_id, f.path, f.line, f.what) for f in findings]


# ---- meta-checks ----


def test_rp1_unknown_top_level_package() -> None:
    found = run_all(FIXTURES / "rp1_unknown_package")
    assert rule_ids(found) == {"RP-1"}
    assert any("rogue" in f.what for f in found)


def test_rp1_empty_ring() -> None:
    found = run_all(FIXTURES / "rp1_empty_ring")
    assert rule_ids(found) == {"RP-1"}
    assert any("matched no files" in f.what for f in found)


def test_rp3_stale_exception() -> None:
    config = Config(
        arch_exceptions=[
            {"rule": "CA-05", "path": "app/domain/nonexistent.py", "reason": "made up", "owner": "nobody"}
        ]
    )
    found = run_all(FIXTURES / "rp3_stale_exception", config)
    assert rule_ids(found) == {"RP-3"}


def test_rp4_baseline_resolved_entry_must_be_removed() -> None:
    found = run_all(FIXTURES / "rp4_baseline")
    assert rule_ids(found) == {"RP-4"}
    assert any("resolved" in f.what for f in found)


def test_rp4_baseline_suppresses_a_still_present_violation() -> None:
    """The other half of the ratchet: an entry that STILL matches a current finding must be
    suppressed from the report entirely (not a FAIL, not an RP-4 either)."""
    config = Config()
    ctx = Ctx(FIXTURES / "ca05_no_constructor", config)
    findings = MECHANICAL_CHECKS["CA-05"](ctx)
    assert findings, "fixture must actually contain a CA-05 violation"
    baseline = FIXTURES / "ca05_no_constructor" / config.baseline_file
    baseline.write_text(findings[0].key + "\n", encoding="utf-8")
    try:
        new, resolved = apply_baseline(findings, baseline)
        assert new == []
        assert resolved == []
    finally:
        baseline.unlink()


def test_rp5_missing_wiring_module() -> None:
    found = run_all(FIXTURES / "rp5_missing_wiring")
    assert rule_ids(found) == {"RP-5"}


# ---- unlayered mode ----


def test_unlayered_fixture_has_no_ring_directories() -> None:
    ctx = Ctx(FIXTURES / "unlayered", Config())
    assert _has_any_ring(ctx) is False


def test_unlayered_smell_scan_finds_the_seeded_smells() -> None:
    ctx = Ctx(FIXTURES / "unlayered", Config())
    found = _smell_scan(ctx)
    ids = rule_ids(found)
    # every shape seeded in fixtures/unlayered/app/service.py must show up under its rule id
    assert {"CA-05", "CA-06", "CA-08", "CA-10", "CA-12", "CA-17"} <= ids, ids


def test_layered_fixture_is_not_treated_as_unlayered() -> None:
    ctx = Ctx(FIXTURES / "clean_ok", Config())
    assert _has_any_ring(ctx) is True


def test_lone_utils_dir_is_not_treated_as_layered() -> None:
    """Part A regression: a vibe-coded repo with only `app/utils/` (plus unrelated `routes/`,
    `db/` dirs that are NOT registered rings) must run smell-scan mode, not be misread as
    layered — that used to flood RP-1 "ring matched no files" / unknown-package findings for
    every unregistered top-level dir."""
    ctx = Ctx(FIXTURES / "unlayered_lone_utils", Config())
    assert _has_any_ring(ctx) is False


def test_lone_utils_smell_scan_has_no_rp1_and_dedupes_ca09() -> None:
    ctx = Ctx(FIXTURES / "unlayered_lone_utils", Config())
    found = _smell_scan(ctx)
    ids = rule_ids(found)
    assert "RP-1" not in ids
    # app/routes/a.py:4 (`return request.app.state.pool`) matches two service-locator patterns
    # (`request\.app` and `app\.state`) — must be reported once, not twice.
    ca09_hits = [f for f in found if f.rule_id == "CA-09" and f.path.endswith("routes/a.py") and f.line == 4]
    assert len(ca09_hits) == 1, ca09_hits


# ---- CLI contract (subprocess, exercises argparse + exit codes + --format json) ----


def _run_cli(*args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(ARCH_DIR / "arch_checks.py"), *args],
        capture_output=True,
        text=True,
        check=False,
    )


def test_cli_exits_1_on_a_violating_fixture() -> None:
    result = _run_cli("--root", str(FIXTURES / "ca06_free_function"))
    assert result.returncode == 1
    assert "CA-06" in result.stdout


def test_cli_exits_0_on_the_clean_fixture() -> None:
    result = _run_cli("--root", str(FIXTURES / "clean_ok"))
    assert result.returncode == 0
    assert "FAIL" not in result.stdout  # the CA-18 "N/A, not adopted" line is expected and fine


def test_cli_reports_unlayered_header_and_json_format() -> None:
    result = _run_cli("--root", str(FIXTURES / "unlayered"), "--format", "json")
    assert result.returncode == 1
    # unlayered --format json prints ONE pretty-printed JSON object: {"header", "findings"}.
    import json

    body = json.loads(result.stdout)
    assert body["header"].startswith("unlayered: smell scan")
    assert body["findings"]


# ---- pydantic is allowed in every ring (thirdparty_allow_everywhere, user decision 2026-09-23) ----

_EVERYWHERE_RINGS = (
    "domain", "use_cases", "utils", "interfaces", "infrastructure/repositories",
)


def _clean_tree_importing(tmp_path: Path, module: str) -> Path:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    for ring in _EVERYWHERE_RINGS:
        target = root / "app" / ring / "uses_lib.py"
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(f"from {module} import BaseModel  # noqa: F401\n")
    return root


def test_pydantic_is_allowed_in_every_ring(tmp_path: Path) -> None:
    assert run_all(_clean_tree_importing(tmp_path, "pydantic")) == []


def test_pydantic_survives_a_config_that_replaces_the_per_ring_lists(tmp_path: Path) -> None:
    root = _clean_tree_importing(tmp_path, "pydantic")
    assert run_all(root, Config(thirdparty_allow={})) == []


def test_pydantic_settings_is_still_restricted(tmp_path: Path) -> None:
    rules = {f.rule_id for f in run_all(_clean_tree_importing(tmp_path, "pydantic_settings"))}
    assert {"CA-02", "CA-03", "CA-07"} <= rules


@pytest.mark.parametrize("module", ["typing_extensions", "attrs", "attr"])
def test_every_default_everywhere_lib_is_allowed_in_every_ring(tmp_path: Path, module: str) -> None:
    assert run_all(_clean_tree_importing(tmp_path, module)) == []
