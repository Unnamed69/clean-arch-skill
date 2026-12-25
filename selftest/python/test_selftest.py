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


def run_all(root: Path, config: Config | None = None, *, with_examples: bool = False) -> list[Finding]:
    """Every mechanical check plus the meta-checks. CA-26 (docstring examples) is orthogonal to the
    ring rules and the one-violation fixtures carry no Example blocks, so it runs only when asked:
    the negative controls (clean_ok, the template) and the CA-26 tests."""
    config = config or Config()
    ctx = Ctx(root, config)
    findings: list[Finding] = []
    for rule_id, fn in MECHANICAL_CHECKS.items():
        if rule_id == "CA-26" and not with_examples:
            continue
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
    # A feature factory under bootstrap/factories/ is wiring split out of the builder: same ban.
    "ca15_factory_await": "CA-15",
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
    assert run_all(FIXTURES / "clean_ok", with_examples=True) == []


def test_ca21_violation_names_file_and_line() -> None:
    """Mutation-verify shape (rules.md Tripwire hygiene): the CA-21 fixture must fail naming the
    exact offending `file:line`, not just the rule id."""
    found = run_all(FIXTURES / "ca21_adapter_imports_policy")
    assert len(found) == 1
    finding = found[0]
    assert finding.rule_id == "CA-21"
    assert finding.path.endswith("app/infrastructure/repositories/bad_repository.py")
    assert finding.line == 4  # the `from app.use_cases.policy import GreetingRenderer` line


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


MECHANISM_BUFFER = """import asyncio
from typing import Protocol

from app.utils.ok import helper


class BatchSink[T](Protocol):
    async def write_batch(self, items: list[T]) -> None: ...


class WriteBehindBuffer[T]:
    def __init__(self, sink: BatchSink[T], capacity: int) -> None:
        self._sink = sink
        self._queue: asyncio.Queue[T] = asyncio.Queue(maxsize=helper(capacity))
"""


def _mechanism_repo(tmp_path: Path, extra_import: str = "") -> Path:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    mech = root / "app" / "infrastructure" / "write_behind"
    mech.mkdir()
    (mech / "write_behind_buffer.py").write_text(extra_import + MECHANISM_BUFFER)
    return root


MECHANISM = Config(mechanism_dirs=["infrastructure/write_behind"])


def test_ca22_declared_mechanism_dir_with_stdlib_only_file_passes(tmp_path: Path) -> None:
    assert run_all(_mechanism_repo(tmp_path), MECHANISM) == []


def test_ca22_undeclared_mechanism_file_is_a_loose_module(tmp_path: Path) -> None:
    found = run_all(_mechanism_repo(tmp_path))
    assert [(f.rule_id, f.path.split("app/", 1)[1]) for f in found] == [
        ("CA-22", "infrastructure/write_behind/write_behind_buffer.py")
    ]


@pytest.mark.parametrize(
    "extra_import,module",
    [
        ("from app.domain.ok import OkEntity\n", "app.domain.ok"),
        ("import app.infrastructure.repositories.ok_repository\n", "app.infrastructure.repositories.ok_repository"),
    ],
)
def test_ca22_mechanism_importing_first_party_outside_utils_fails(
    tmp_path: Path, extra_import: str, module: str
) -> None:
    found = run_all(_mechanism_repo(tmp_path, extra_import), MECHANISM)
    assert [(f.rule_id, f.line, f.what) for f in found] == [
        (
            "CA-22",
            1,
            (
                f"mechanism dir `infrastructure/write_behind` imports `{module}`; a mechanism knows "
                "no store, entity or port"
            ),
        )
    ]


def test_ca22_declared_mechanism_dir_missing_fails_loudly(tmp_path: Path) -> None:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    found = run_all(root, MECHANISM)
    assert [(f.rule_id, f.what) for f in found] == [
        ("CA-22", "mechanism dir `infrastructure/write_behind` matches no source file")
    ]


def _findings_view(found: list[Finding]) -> list[tuple[str, str, int, str]]:
    return [(f.rule_id, f.path.split("repo/", 1)[-1], f.line, f.what) for f in found]


@pytest.mark.parametrize(
    "extra_import,passes",
    [("import asyncpg\n", False), ("from pydantic import BaseModel\n", True)],
)
def test_ca22_mechanism_third_party_import_only_from_the_everywhere_list(
    tmp_path: Path, extra_import: str, passes: bool
) -> None:
    found = run_all(_mechanism_repo(tmp_path, extra_import), MECHANISM)
    failure = (
        "CA-22",
        "app/infrastructure/write_behind/write_behind_buffer.py",
        1,
        "mechanism dir `infrastructure/write_behind` imports third-party `asyncpg`; a mechanism is "
        "stdlib-only",
    )
    expected = [] if passes else [failure]
    assert _findings_view(found) == expected


_BAD_MECHANISM_ENTRY = (
    "must be a sub-dir of infrastructure/ disjoint from providers/, repositories/ and generated dirs"
)


@pytest.mark.parametrize(
    "entries,bad_entry",
    [
        (["infrastructure"], "infrastructure"),
        (["utils"], "utils"),
        (["infrastructure/providers/x"], "infrastructure/providers/x"),
        (["infrastructure/repositories"], "infrastructure/repositories"),
        (["infrastructure/sqlc/inner"], "infrastructure/sqlc/inner"),
        (["infrastructure/settings"], "infrastructure/settings"),
        (["infrastructure/write_behind", "infrastructure/write_behind/"], "infrastructure/write_behind"),
    ],
)
def test_ca22_invalid_mechanism_dir_entry_is_a_config_finding(
    tmp_path: Path, entries: list[str], bad_entry: str
) -> None:
    root = _mechanism_repo(tmp_path)
    config = Config(mechanism_dirs=entries, generated_dirs=["infrastructure/sqlc"])
    found = [f for f in run_all(root, config) if f.line == 0]
    assert _findings_view(found) == [
        ("CA-22", f"app/{bad_entry}", 0, f"mechanism dir `{bad_entry}` {_BAD_MECHANISM_ENTRY}")
    ]


def test_ca22_whole_infrastructure_as_mechanism_dir_keeps_the_loose_file_check(tmp_path: Path) -> None:
    found = run_all(_mechanism_repo(tmp_path), Config(mechanism_dirs=["infrastructure"]))
    assert [(f.rule_id, f.path.split("app/", 1)[1], f.line) for f in found] == [
        ("CA-22", "infrastructure", 0),
        ("CA-22", "infrastructure/write_behind/write_behind_buffer.py", 1),
    ]


_IMPORTS_MECHANISM = "from app.infrastructure.write_behind.write_behind_buffer import WriteBehindBuffer\n"


@pytest.mark.parametrize(
    "rel,passes",
    [
        ("infrastructure/providers/buffered_provider.py", False),
        ("infrastructure/repositories/buffered_repository.py", True),
        ("bootstrap/buffer_wiring.py", True),
    ],
)
def test_ca22_only_repositories_compose_a_mechanism(tmp_path: Path, rel: str, passes: bool) -> None:
    root = _mechanism_repo(tmp_path)
    (root / "app" / rel).write_text(
        _IMPORTS_MECHANISM
        + "\n\nclass Buffered:\n    def __init__(self, buffer: WriteBehindBuffer[int]) -> None:\n"
        "        self._buffer = buffer\n"
    )
    found = run_all(root, MECHANISM)
    failure = (
        "CA-22",
        f"app/{rel}",
        1,
        "provider imports mechanism `infrastructure/write_behind`; only repositories compose a mechanism",
    )
    expected = [] if passes else [failure]
    assert _findings_view(found) == expected


def test_ca22_generated_code_importing_a_mechanism_fails(tmp_path: Path) -> None:
    root = _mechanism_repo(tmp_path)
    gen = root / "app" / "infrastructure" / "sqlc"
    gen.mkdir()
    (gen / "queries.py").write_text(_IMPORTS_MECHANISM)
    config = Config(mechanism_dirs=MECHANISM.mechanism_dirs, generated_dirs=["infrastructure/sqlc"])
    found = run_all(root, config)
    assert [(f.rule_id, f.path.split("repo/", 1)[-1]) for f in found] == [
        ("CA-22", "app/infrastructure/sqlc/queries.py")
    ]


# ---- relative imports resolve against the importing file's package ----


def test_relative_import_of_a_port_from_a_handler_is_ca16(tmp_path: Path) -> None:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    handler = root / "app" / "interfaces" / "http" / "ok_http_handler.py"
    handler.parent.mkdir()
    handler.write_text(
        "from ...use_cases.ports import OkPort\n\n\nclass OkHttpHandler:\n"
        "    def __init__(self, port: OkPort) -> None:\n        self._port = port\n"
    )
    assert _findings_view(run_all(root)) == [
        (
            "CA-16",
            "app/interfaces/http/ok_http_handler.py",
            1,
            "interfaces imports `app.use_cases.ports` directly",
        )
    ]


def test_relative_import_of_the_domain_from_a_mechanism_is_ca22(tmp_path: Path) -> None:
    found = run_all(_mechanism_repo(tmp_path, "from ...domain.ok import OkEntity\n"), MECHANISM)
    assert [(f.rule_id, f.line, f.what) for f in found] == [
        (
            "CA-22",
            1,
            "mechanism dir `infrastructure/write_behind` imports `app.domain.ok`; a mechanism knows no "
            "store, entity or port",
        )
    ]


def test_relative_import_of_a_sibling_inside_a_mechanism_passes(tmp_path: Path) -> None:
    root = _mechanism_repo(tmp_path, "from . import buffer_limits\n")
    (root / "app" / "infrastructure" / "write_behind" / "buffer_limits.py").write_text("import math\n")
    assert run_all(root, MECHANISM) == []


def test_relative_import_inside_a_ports_package_init_stays_clean(tmp_path: Path) -> None:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    (root / "app" / "use_cases" / "ports" / "__init__.py").write_text("from .ok_port import OkPort\n")
    assert run_all(root) == []


# ---- a subscripted or dotted Protocol base is still a Protocol ----

_GENERIC_PORT = """import typing
from typing import Protocol, TypeVar

T = TypeVar("T")


class {name}({base}):
    def get(self, key: {param}) -> T: ...
"""


def _port_tree(tmp_path: Path, base: str, param: str) -> Path:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    source = _GENERIC_PORT.format(name="LookupPort", base=base, param=param)
    (root / "app" / "use_cases" / "ports" / "lookup_port.py").write_text(source)
    return root


@pytest.mark.parametrize("base", ["Protocol[T]", "typing.Protocol[T]", "typing.Protocol"])
def test_subscripted_or_dotted_protocol_without_init_passes_ca05(tmp_path: Path, base: str) -> None:
    assert run_all(_port_tree(tmp_path, base, "str")) == []


@pytest.mark.parametrize("base", ["Protocol[T]", "typing.Protocol"])
def test_subscripted_or_dotted_protocol_port_with_a_tuple_fails_ca11(tmp_path: Path, base: str) -> None:
    found = run_all(_port_tree(tmp_path, base, "tuple[str, int]"))
    assert [(f.rule_id, f.symbol) for f in found] == [("CA-11", "LookupPort.get")]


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


@pytest.mark.parametrize(
    "fixture_name,offender,expected_rule",
    [
        ("ca17_while_true", "app/use_cases/ok.py", "CA-17"),
        ("ca21_adapter_imports_policy", "app/use_cases/policy.py", "CA-21"),
    ],
)
def test_path_scoped_checks_cover_the_nested_policies_dir(
    tmp_path: Path, fixture_name: str, offender: str, expected_rule: str
) -> None:
    """CA-17 scans the whole use_cases ring and CA-21 flags any non-contract use_cases import;
    both must still fire when the offending policy sits in `use_cases/<feature>/policies/`."""
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / fixture_name, root)
    policies = root / "app" / "use_cases" / "greetings" / "policies"
    policies.mkdir(parents=True)
    (root / offender).rename(policies / "greeting_renderer.py")
    repo = root / "app" / "infrastructure" / "repositories" / "bad_repository.py"
    if repo.exists():
        repo.write_text(
            repo.read_text().replace(
                "app.use_cases.policy", "app.use_cases.greetings.policies.greeting_renderer"
            )
        )
    found = run_all(root)
    assert rule_ids(found) == {expected_rule}, [(f.rule_id, f.path, f.line) for f in found]


def test_the_template_itself_yields_nothing() -> None:
    """The clean fixture required by the packet brief: the template project this skill ships is
    itself the positive proof that a from-scratch `init` starts with zero findings."""
    template_root = REPO_ROOT / "templates" / "python"
    findings = run_all(template_root, with_examples=True)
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


# ---- CA-02 counts TYPE_CHECKING imports: a driver type in a port is a coupling with no runtime edge ----


def _clean_tree_with(tmp_path: Path, rel: str, source: str) -> Path:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    (root / "app" / rel).write_text(source)
    return root


def test_ca02_port_taking_a_driver_session_under_type_checking_fails(tmp_path: Path) -> None:
    root = _clean_tree_with(
        tmp_path,
        "use_cases/ports/progress_port.py",
        "from typing import TYPE_CHECKING, Protocol\n"
        "\n"
        "if TYPE_CHECKING:\n"
        "    from motor.motor_asyncio import AsyncIOMotorClientSession\n"
        "\n"
        "\n"
        "class ProgressPort(Protocol):\n"
        '    async def save(self, session: "AsyncIOMotorClientSession") -> None: ...\n',
    )
    assert [(f.rule_id, f.path, f.line, f.what) for f in run_all(root)] == [
        ("CA-02", "app/use_cases/ports/progress_port.py", 4, "use_cases imports third-party `motor`"),
    ]


def test_ca02_domain_importing_a_driver_type_under_type_checking_fails(tmp_path: Path) -> None:
    root = _clean_tree_with(
        tmp_path,
        "domain/typed.py",
        "from typing import TYPE_CHECKING\n\nif TYPE_CHECKING:\n    from bson import ObjectId  # noqa: F401\n",
    )
    assert [(f.rule_id, f.line) for f in run_all(root)] == [("CA-02", 4)]


def test_ca02_type_checking_import_of_an_everywhere_lib_passes(tmp_path: Path) -> None:
    root = _clean_tree_with(
        tmp_path,
        "use_cases/typed.py",
        "from typing import TYPE_CHECKING\n\nif TYPE_CHECKING:\n    from pydantic import BaseModel  # noqa: F401\n",
    )
    assert run_all(root) == []


# ---- CA-23 placement-manifest (config-driven over a copy of clean_ok) ----

from arch_checks import NO_CLASSES, NOT_AN_ADAPTER, glob_regex, project_config  # noqa: E402

CLEAN_OK_PLACEMENTS = [
    {"glob": "app/utils/*.py", "role": "helpers", "class_names": NO_CLASSES},
    {"glob": "app/domain/*.py", "role": "entities", "class_names": NOT_AN_ADAPTER},
    {"glob": "app/use_cases/ports/*_port.py", "role": "ports", "class_names": r"\w+Port"},
    {"glob": "app/use_cases/*.py", "role": "interactors + policies", "class_names": NOT_AN_ADAPTER},
    {"glob": "app/interfaces/*.py", "role": "handlers", "class_names": r"\w*Handler"},
    {
        "glob": "app/infrastructure/providers/*_provider.py",
        "role": "providers",
        "class_names": r"\w+(Provider|Adapter)",
    },
    {
        "glob": "app/infrastructure/repositories/*_repository.py",
        "role": "repositories",
        "class_names": r"\w+Repository",
    },
    {"glob": "app/bootstrap/container_builder.py", "role": "wiring", "class_names": r"ContainerBuilder"},
]


def _ca23_tree(tmp_path: Path) -> Path:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    return root


def _ca23(root: Path, placements: list[dict] | None = None, **overrides) -> list[Finding]:
    config = Config(placements=CLEAN_OK_PLACEMENTS if placements is None else placements, **overrides)
    return run_all(root, config)


def _ca23_view(found: list[Finding]) -> list[tuple[str, str, int]]:
    return [(f.rule_id, f.path.split("repo/", 1)[-1], f.line) for f in found]


def test_ca23_not_adopted_is_na() -> None:
    ctx = Ctx(FIXTURES / "clean_ok", Config())
    assert MECHANICAL_CHECKS["CA-23"](ctx) is None
    result = _run_cli("--root", str(FIXTURES / "clean_ok"))
    assert "N/A   CA-23" in result.stdout


def test_ca23_full_manifest_is_green(tmp_path: Path) -> None:
    assert _ca23(_ca23_tree(tmp_path)) == []


def test_ca23_a_unmatched_file(tmp_path: Path) -> None:
    root = _ca23_tree(tmp_path)
    (root / "app" / "bootstrap" / "boot_helpers.py").write_text(
        "class BootHelpers:\n    def __init__(self) -> None:\n        self.x = 1\n"
    )
    found = _ca23(root)
    assert [(r, p) for r, p, _ in _ca23_view(found)] == [("CA-23", "app/bootstrap/boot_helpers.py")]
    assert "matches no placement row" in found[0].what


def test_ca23_b_class_name_does_not_match_its_row(tmp_path: Path) -> None:
    root = _ca23_tree(tmp_path)
    (root / "app" / "infrastructure" / "repositories" / "greeting_repository.py").write_text(
        "class GreetingStoreImpl:\n    def __init__(self) -> None:\n        self.x = 1\n"
        "\n\nclass _PrivateHelper:\n    def __init__(self) -> None:\n        self.y = 2\n"
    )
    found = _ca23(root)
    assert _ca23_view(found) == [("CA-23", "app/infrastructure/repositories/greeting_repository.py", 1)]
    assert "GreetingStoreImpl" in found[0].what  # the private class is not name-policed


def test_ca23_c_banned_suffix_anywhere(tmp_path: Path) -> None:
    root = _ca23_tree(tmp_path)
    (root / "app" / "use_cases" / "sweep.py").write_text(
        "class SweepScheduler:\n    def __init__(self) -> None:\n        self.x = 1\n"
        "\n\nclass _SweepDriver:\n    def __init__(self) -> None:\n        self.y = 2\n"
    )
    found = _ca23(root)
    assert _ca23_view(found) == [
        ("CA-23", "app/use_cases/sweep.py", 1),
        ("CA-23", "app/use_cases/sweep.py", 6),
    ]
    assert all("banned suffix" in f.what for f in found)
    # the suffix list is config: emptied, the same tree is green
    assert _ca23(root, banned_type_suffixes=[]) == []


def test_ca23_d_dead_row(tmp_path: Path) -> None:
    root = _ca23_tree(tmp_path)
    dead = {"glob": "app/use_cases/errors.py", "role": "application errors", "class_names": r"\w+Error"}
    found = _ca23(root, [dead, *CLEAN_OK_PLACEMENTS])
    assert [(f.rule_id, f.path, f.symbol) for f in found] == [("CA-23", "app/use_cases/errors.py", "dead-row")]


def test_ca23_first_match_wins(tmp_path: Path) -> None:
    """A broad row listed BEFORE a specific one shadows it: the specific row goes dead."""
    root = _ca23_tree(tmp_path)
    broad_first = [
        {"glob": "app/use_cases/**/*.py", "role": "anything in use cases", "class_names": None},
        *CLEAN_OK_PLACEMENTS,
    ]
    dead = {f.path for f in _ca23(root, broad_first) if f.symbol == "dead-row"}
    assert dead == {"app/use_cases/ports/*_port.py", "app/use_cases/*.py"}


def test_ca23_skips_generated_dirs(tmp_path: Path) -> None:
    root = _ca23_tree(tmp_path)
    gen = root / "app" / "infrastructure" / "sqlc"
    gen.mkdir()
    (gen / "queries.py").write_text("class QueriesDriver:\n    pass\n\n\ndef q() -> None:\n    return None\n")
    assert _ca23(root, generated_dirs=["infrastructure/sqlc"]) == []


@pytest.mark.parametrize(
    "glob,path,expected",
    [
        ("app/*.py", "app/main.py", True),
        ("app/*.py", "app/utils/text.py", False),  # `*` never crosses `/`
        ("app/**/__init__.py", "app/__init__.py", True),  # `**/` matches zero dirs
        ("app/**/__init__.py", "app/a/b/__init__.py", True),
        ("app/infrastructure/providers/*/*_provider.py", "app/infrastructure/providers/pg/pg_provider.py", True),
        ("app/infrastructure/providers/*/*_provider.py", "app/infrastructure/providers/pg_provider.py", False),
        ("app/use_cases/?.py", "app/use_cases/a.py", True),
        ("app/use_cases/a.py", "app/use_cases/aXpy", False),  # `.` is literal
    ],
)
def test_ca23_glob_semantics(glob: str, path: str, expected: bool) -> None:
    assert bool(glob_regex(glob).fullmatch(path)) is expected


def test_ca23_template_ships_adopted_and_green() -> None:
    template_root = REPO_ROOT / "templates" / "python"
    ctx = Ctx(template_root, project_config())
    assert ctx.config.placements, "the template must ship a filled PROJECT_PLACEMENTS"
    assert MECHANICAL_CHECKS["CA-23"](ctx) == []
    assert run_all(template_root, project_config(), with_examples=True) == []


@pytest.mark.parametrize(
    "rel,source",
    [
        # a role-noun policy dropped in the interactor dir
        ("app/use_cases/greetings/farewell_renderer.py", "class FarewellRenderer:\n"),
        # a verb-first interactor dropped in the policies dir
        ("app/use_cases/greetings/policies/create_farewell.py", "class CreateFarewell:\n"),
        # a `*Policy` catch-all name fits neither allow-list
        ("app/use_cases/greetings/policies/farewell_policy.py", "class FarewellPolicy:\n"),
    ],
)
def test_ca23_template_separates_interactors_from_policies(tmp_path: Path, rel: str, source: str) -> None:
    """The template's closed allow-lists: interactors verb-first in `use_cases/<feature>/`,
    policies by role noun in `use_cases/<feature>/policies/`; a name in the wrong home fails."""
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(
        REPO_ROOT / "templates" / "python",
        root,
        ignore=shutil.ignore_patterns(".venv", "*cache*", "uv.lock"),
    )
    target = root / rel
    target.write_text(source + "    def __init__(self) -> None:\n        self.x = 1\n")
    found = MECHANICAL_CHECKS["CA-23"](Ctx(root, project_config()))
    assert [(f.rule_id, f.path.split("repo/", 1)[-1], f.line) for f in found] == [("CA-23", rel, 1)]


# ---- CA-07: a repository never imports a sibling repository ----

_SIBLING_REPOSITORY = "class {name}:\n    def __init__(self, x: int) -> None:\n        self._x = x\n"


def _repositories_tree(tmp_path: Path, pg_import: str) -> Path:
    import shutil

    root = tmp_path / "repo"
    shutil.copytree(FIXTURES / "clean_ok", root)
    repos = root / "app" / "infrastructure" / "repositories"
    for pkg, module, name in [
        ("postgres", "pg_rows", "PgRows"),
        ("opensearch", "os_repository", "OsRepository"),
    ]:
        (repos / pkg).mkdir(exist_ok=True)
        (repos / pkg / f"{module}.py").write_text(_SIBLING_REPOSITORY.format(name=name))
    (repos / "postgres" / "pg_repository.py").write_text(
        pg_import + _SIBLING_REPOSITORY.format(name="PgRepository")
    )
    return root


@pytest.mark.parametrize(
    "pg_import",
    [
        "from app.infrastructure.repositories.opensearch.os_repository import OsRepository\n",
        "from ..opensearch.os_repository import OsRepository\n",
        "import app.infrastructure.repositories.opensearch\n",
        "from typing import TYPE_CHECKING\nif TYPE_CHECKING:\n    from ..opensearch.os_repository import OsRepository\n",
    ],
)
def test_ca07_repository_importing_a_sibling_repository_fails(tmp_path: Path, pg_import: str) -> None:
    found = run_all(_repositories_tree(tmp_path, pg_import))
    assert [(f.rule_id, f.path.split("repo/", 1)[-1], f.line, f.what, f.fix) for f in found] == [
        (
            "CA-07",
            "app/infrastructure/repositories/postgres/pg_repository.py",
            pg_import.count("\n"),  # the import sits on the prelude's last line
            "repository `postgres` imports sibling repository `opensearch`",
            "needing another store's capability → a narrow Protocol owned by the consumer, "
            "satisfied structurally by the concrete repository, wired in bootstrap",
        )
    ]


@pytest.mark.parametrize(
    "pg_import",
    [
        "from app.infrastructure.repositories.postgres.pg_rows import PgRows\n",
        "from .pg_rows import PgRows\n",
        "from app.infrastructure.providers.ok_provider import OkProvider\n",
    ],
)
def test_ca07_repository_importing_its_own_subpackage_or_a_provider_passes(
    tmp_path: Path, pg_import: str
) -> None:
    assert run_all(_repositories_tree(tmp_path, pg_import)) == []


def test_ca07_root_repository_module_importing_a_subpackage_passes(tmp_path: Path) -> None:
    root = _repositories_tree(tmp_path, "")
    root_module = root / "app" / "infrastructure" / "repositories" / "ok_repository.py"
    root_module.write_text(
        "from app.infrastructure.repositories.postgres.pg_repository import PgRepository\n"
        + root_module.read_text()
    )
    assert run_all(root) == []


@pytest.mark.parametrize(
    "pg_import",
    [
        "from app.infrastructure.repositories.ok_repository import OkRepository\n",
        "from ..ok_repository import OkRepository\n",
        "import app.infrastructure.repositories\n",
    ],
)
def test_ca07_subpackage_importing_a_root_repository_module_passes(tmp_path: Path, pg_import: str) -> None:
    assert run_all(_repositories_tree(tmp_path, pg_import)) == []


# ---- CA-24 sources-are-tracked: needs git; N/A outside a work tree ----

import shutil as _shutil  # noqa: E402

needs_git = pytest.mark.skipif(_shutil.which("git") is None, reason="git is not on PATH")


def _git_repo(tmp_path: Path, gitignore: str) -> Path:
    root = tmp_path / "repo"
    _shutil.copytree(FIXTURES / "clean_ok", root)
    subprocess.run(["git", "init", "-q"], cwd=root, check=True)
    (root / ".gitignore").write_text(gitignore)
    return root


@needs_git
def test_ca24_gitignored_source_package_fails_naming_path_and_rule(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, "build\n")
    provider = root / "app" / "infrastructure" / "providers" / "build" / "x_provider.py"
    provider.parent.mkdir()
    provider.write_text("class XProvider:\n    def __init__(self) -> None:\n        self.x = 1\n")
    found = run_all(root)
    assert [(f.rule_id, f.path, f.what, f.fix) for f in found] == [
        (
            "CA-24",
            "app/infrastructure/providers/build/x_provider.py",
            "`app/infrastructure/providers/build/x_provider.py` is ignored by `.gitignore:1:build`",
            "rename the package after what it holds (`build_info`, not `build`) or narrow the "
            ".gitignore pattern",
        )
    ]


@needs_git
def test_ca24_gitignored_build_file_fails(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, "# lockfiles\nuv.lock\n")
    (root / "uv.lock").write_text("version = 1\n")
    (root / "pyproject.toml").write_text("[project]\nname = 'x'\n")
    found = run_all(root)
    assert [(f.rule_id, f.path) for f in found] == [("CA-24", "uv.lock")]
    assert ".gitignore:2:uv.lock" in found[0].what


@needs_git
def test_ca24_reinclude_pattern_is_not_a_hit(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, "*.py\n!app/**/*.py\n")
    assert MECHANICAL_CHECKS["CA-24"](Ctx(root, Config())) == []


@needs_git
def test_ca24_clean_git_repo_passes(tmp_path: Path) -> None:
    root = _git_repo(tmp_path, "__pycache__/\n*.pyc\n")
    (root / "pyproject.toml").write_text("[project]\nname = 'x'\n")
    assert MECHANICAL_CHECKS["CA-24"](Ctx(root, Config())) == []
    assert run_all(root) == []


def test_ca24_outside_a_git_work_tree_is_na(tmp_path: Path) -> None:
    root = tmp_path / "repo"
    _shutil.copytree(FIXTURES / "clean_ok", root)
    git = _shutil.which("git")
    if git is not None:
        probe = subprocess.run(
            [git, "rev-parse", "--is-inside-work-tree"], cwd=root, capture_output=True, text=True, check=False
        )
        if probe.returncode == 0:
            pytest.skip("pytest's tmp dir sits inside a git work tree")
    assert MECHANICAL_CHECKS["CA-24"](Ctx(root, Config())) is None
    result = _run_cli("--root", str(root))
    assert result.returncode == 0
    assert "N/A   CA-24  git unavailable or the root is not inside a git work tree" in result.stdout


# ---- CA-25 named-predicates-over-negated-compounds ----

_CONDITION = """class Condition:
    def __init__(self, a: int, b: int) -> None:
        self._a = a
        self._b = b

    def holds(self) -> bool:
        a, b, s, x, n, m = self._a, self._b, self._a, self._b, 1, 2
        return {expr}
"""


def _condition_tree(tmp_path: Path, expr: str) -> Path:
    root = tmp_path / "repo"
    _shutil.copytree(FIXTURES / "clean_ok", root)
    (root / "app" / "use_cases" / "condition.py").write_text(_CONDITION.format(expr=expr))
    return root


@pytest.mark.parametrize("expr", ["not (a and b)", "not (a or b)", "n < m and not (a or b)"])
def test_ca25_not_over_and_or_fails(tmp_path: Path, expr: str) -> None:
    found = run_all(_condition_tree(tmp_path, expr))
    assert [(f.rule_id, f.path.split("repo/", 1)[-1], f.line, f.what, f.fix) for f in found] == [
        (
            "CA-25",
            "app/use_cases/condition.py",
            8,
            "`not (...)` over an and/or",
            "extract a named predicate (`while not self._drained()`); never De Morgan it into "
            "`not a or not b`",
        )
    ]


@pytest.mark.parametrize("expr", ["not a or not b", "n < m and not s", "not x", "not (n < m)"])
def test_ca25_de_morgan_form_and_simple_mixes_pass(tmp_path: Path, expr: str) -> None:
    assert run_all(_condition_tree(tmp_path, expr)) == []


def test_ca25_switched_off_is_na(tmp_path: Path) -> None:
    root = _condition_tree(tmp_path, "not (a and b)")
    config = Config(negated_compound_check=False)
    assert MECHANICAL_CHECKS["CA-25"](Ctx(root, config)) is None
    assert run_all(root, config) == []


def test_ca25_skips_generated_dirs(tmp_path: Path) -> None:
    root = tmp_path / "repo"
    _shutil.copytree(FIXTURES / "clean_ok", root)
    gen = root / "app" / "infrastructure" / "sqlc"
    gen.mkdir()
    (gen / "queries.py").write_text("def q(a: bool, b: bool) -> bool:\n    return not (a and b)\n")
    assert run_all(root, Config(generated_dirs=["infrastructure/sqlc"])) == []


# ---- CA-26 function-examples ----

_REPORT = """class RevenueReport:
    def __init__(self, currency: str) -> None:
        self._currency = currency

    def total(self, amounts: list[int], *, game_id: str) -> str:
{doc}        return f"{{sum(amounts)}} {{self._currency}}"
"""

_COMPLIANT_DOC = """        \"\"\"Sum of the amounts in the report currency.

        Example:
            >>> revenue_report = RevenueReport("VND")
            >>> revenue_report.total([1200, 800], game_id="ptg")
            '2000 VND'
        \"\"\"
"""


def _example_doc(*lines: str, indent: int = 8) -> str:
    """A block-only docstring at `indent` holding `lines` under an `Example:` header."""
    pad = " " * indent
    body = "".join(f"{pad}    {line}\n" for line in lines)
    return f'{pad}"""\n{pad}Example:\n{body}{pad}"""\n'


def _def_line(source: str, name: str) -> int:
    """1-based line of `def name(` / `async def name(` in `source`."""
    heads = (f"def {name}(", f"async def {name}(")
    return next(i for i, line in enumerate(source.splitlines(), 1) if line.strip().startswith(heads))


def _examples_tree(tmp_path: Path, source: str, rel: str = "app/use_cases/report.py") -> Path:
    root = tmp_path / "repo"
    _shutil.copytree(FIXTURES / "clean_ok", root)
    (root / rel).write_text(source)
    return root


def _ca26_view(root: Path, config: Config | None = None) -> list[tuple[str, str, int, str]]:
    found = MECHANICAL_CHECKS["CA-26"](Ctx(root, config or Config())) or []
    return [(f.rule_id, f.path.split("repo/", 1)[-1], f.line, f.what) for f in found]


def test_ca26_positional_keyword_only_and_return_sample_pass(tmp_path: Path) -> None:
    root = _examples_tree(tmp_path, _REPORT.format(doc=_COMPLIANT_DOC))
    assert run_all(root, with_examples=True) == []


@pytest.mark.parametrize(
    "doc,what",
    [
        ("", "no docstring"),
        ('        """Sum of the amounts in the report currency."""\n', "no Example section"),
        (
            _example_doc('>>> revenue_report.average([1200, 800], game_id="ptg")', "'1000 VND'"),
            "no example call",
        ),
        (
            _example_doc(">>> revenue_report.total([1200, 800])", "'2000 VND'"),
            "uncovered parameters: game_id",
        ),
        (
            _example_doc('>>> revenue_report.total([1200, 800], "ptg")', "'2000 VND'"),
            "uncovered parameters: game_id",
        ),
        (_example_doc(">>> revenue_report.total()", "'0 VND'"), "uncovered parameters: amounts, game_id"),
        (_example_doc('>>> revenue_report.total([1200, 800], game_id="ptg")'), "no return sample"),
    ],
)
def test_ca26_each_failure_kind_names_the_def_line(tmp_path: Path, doc: str, what: str) -> None:
    root = _examples_tree(tmp_path, _REPORT.format(doc=doc))
    found = run_all(root, with_examples=True)
    assert [(f.rule_id, f.path.split("repo/", 1)[-1], f.line, f.what, f.symbol) for f in found] == [
        ("CA-26", "app/use_cases/report.py", 5, f"RevenueReport.total: {what}", "RevenueReport.total")
    ]
    assert found[0].fix == (
        "add an `Example:` block with `>>>` call (args + kwargs) and its return sample; "
        "`# doctest: +SKIP` when impure"
    )


_SHAPES = """from typing import overload


class RevenueReport:
    def __init__(self, currency: str) -> None:
        self._currency = currency

    def __repr__(self) -> str:
        return f"RevenueReport({{self._currency!r}})"

    @overload
    def scale(self, factor: int) -> int: ...
    @overload
    def scale(self, factor: float) -> float: ...
    def scale(self, factor):
{scale_doc}        def _clamp(value):
            return value

        return _clamp(factor)

    def record(self, amount: int) -> None:
{record_doc}        self._last = amount

    @property
    def currency(self) -> str:
{currency_doc}        return self._currency

    async def fetch(self, game_id: str) -> int:
        \"\"\"Example:
            >>> await revenue_report.fetch("ptg")  # doctest: +SKIP
            2000
        \"\"\"
        return 2000

    def tag(self, amount: int, *, game_id: str) -> str:
{tag_doc}        return f"{{game_id}}:{{amount}}"
"""


def _shapes(**docs: str) -> str:
    defaults = {
        "scale_doc": _example_doc(">>> revenue_report.scale(2)", "2"),
        "record_doc": _example_doc(">>> revenue_report.record(1200)  # doctest: +SKIP"),
        "currency_doc": _example_doc(">>> revenue_report.currency", "'VND'"),
        "tag_doc": _example_doc(
            ">>> revenue_report.tag(  # doctest: +SKIP",
            '...     1200, game_id="ptg"',
            "... )",
            "'ptg:1200'",
        ),
    }
    return _SHAPES.format(**{**defaults, **docs})


def test_ca26_exemptions_and_accepted_example_shapes_pass(tmp_path: Path) -> None:
    """Dunders, `@overload` stubs and the closure need no example; `-> None` needs no output line;
    a `@property` is shown by attribute access; an `await` call line (header on the quote line)
    parses; a `# doctest: +SKIP` directive before `...` continuation lines is ignored."""
    root = _examples_tree(tmp_path, _shapes())
    assert run_all(root, with_examples=True) == []


_TAG_MISSING_KEYWORD = _example_doc(
    ">>> revenue_report.tag(  # doctest: +SKIP", "...     1200", "... )", "'ptg:1200'"
)


@pytest.mark.parametrize(
    "docs,name,what",
    [
        ({"record_doc": _example_doc(">>> revenue_report.total(1200)")}, "record", "no example call"),
        ({"currency_doc": _example_doc(">>> revenue_report.record(1)")}, "currency", "no example call"),
        ({"currency_doc": _example_doc(">>> revenue_report.currency")}, "currency", "no return sample"),
        ({"tag_doc": _TAG_MISSING_KEYWORD}, "tag", "uncovered parameters: game_id"),
    ],
)
def test_ca26_shapes_still_fire(tmp_path: Path, docs: dict[str, str], name: str, what: str) -> None:
    """The accepted shapes above are not blanket passes: each fails once its example is wrong."""
    source = _shapes(**docs)
    root = _examples_tree(tmp_path, source)
    assert _ca26_view(root) == [
        ("CA-26", "app/use_cases/report.py", _def_line(source, name), f"RevenueReport.{name}: {what}")
    ]


_SIGNATURES = """class Labels:
    def __init__(self, prefix: str) -> None:
        self._prefix = prefix

    def tag(self, *labels: str, **extra: str) -> str:
{tag_doc}        return self._prefix

    @staticmethod
    def parse(text: str) -> int:
{parse_doc}        return int(text)

    class Row:
        def render(self, value: int) -> str:
{render_doc}            return str(value)
"""


def _signatures(**docs: str) -> str:
    defaults = {
        "tag_doc": _example_doc('>>> labels.tag("dau", source="etl")', "'kpi'"),
        "parse_doc": _example_doc('>>> Labels.parse("12")', "12"),
        "render_doc": _example_doc(">>> row.render(7)", "'7'", indent=12),
    }
    return _SIGNATURES.format(**{**defaults, **docs})


def _tag_doc(call: str) -> dict[str, str]:
    return {"tag_doc": _example_doc(call, "'kpi'")}


@pytest.mark.parametrize(
    "docs,expected",
    [
        ({}, []),
        (_tag_doc('>>> labels.tag(source="etl")'), [("tag", "Labels.tag: uncovered parameters: *labels")]),
        (_tag_doc('>>> labels.tag("dau")'), [("tag", "Labels.tag: uncovered parameters: **extra")]),
        (_tag_doc(">>> labels.tag(*names, **meta)"), []),
        (
            {"parse_doc": _example_doc(">>> Labels.parse()", "0")},
            [("parse", "Labels.parse: uncovered parameters: text")],
        ),
        ({"render_doc": ""}, [("render", "Labels.Row.render: no docstring")]),
    ],
)
def test_ca26_variadics_staticmethod_and_nested_classes(
    tmp_path: Path, docs: dict[str, str], expected: list[tuple[str, str]]
) -> None:
    """`*args` needs a positional beyond the declared ones, `**kwargs` an undeclared keyword (a
    `*starred` / `**mapping` covers them); a staticmethod keeps its first parameter; a method of a
    nested class is scanned under its dotted qualname."""
    source = _signatures(**docs)
    root = _examples_tree(tmp_path, source)
    assert [(line, what) for _rule, _path, line, what in _ca26_view(root)] == [
        (_def_line(source, name), what) for name, what in expected
    ]


def test_ca26_skips_generated_dirs(tmp_path: Path) -> None:
    root = _examples_tree(tmp_path, "def query(game_id: str) -> str:\n    return game_id\n", "app/utils/q.py")
    gen = root / "app" / "infrastructure" / "sqlc"
    gen.mkdir()
    (root / "app" / "utils" / "q.py").rename(gen / "queries.py")
    assert _ca26_view(root, Config(generated_dirs=["infrastructure/sqlc"])) == []
    assert _ca26_view(root) == [("CA-26", "app/infrastructure/sqlc/queries.py", 1, "query: no docstring")]


def test_ca26_switched_off_is_na(tmp_path: Path) -> None:
    import json

    root = _examples_tree(tmp_path, _REPORT.format(doc=""))
    config = Config(function_examples_check=False)
    assert MECHANICAL_CHECKS["CA-26"](Ctx(root, config)) is None
    assert run_all(root, config, with_examples=True) == []
    overrides = tmp_path / "overrides.json"
    overrides.write_text(json.dumps({"function_examples_check": False}))
    result = _run_cli("--root", str(root), "--config", str(overrides))
    assert "N/A   CA-26  switched off (Config.function_examples_check is false)" in result.stdout
    assert "CA-26 function-examples" not in result.stdout


# ---- CA-30 no-flag-arguments ----

_CA30_FIX = "pass what the flag was worked out from, a named value, or split the function in two (CA-30)"

# The method under test starts at line 9.
_ERROR_RULES = """from collections.abc import Callable
from typing import Optional, overload


class ErrorRules:
    def __init__(self, limit: int) -> None:
        self._limit = limit

{method}
"""


def _flags_tree(tmp_path: Path, source: str, rel: str = "app/use_cases/error_rules.py") -> Path:
    root = tmp_path / "repo"
    _shutil.copytree(FIXTURES / "clean_ok", root)
    (root / rel).write_text(source)
    return root


def _ca30_view(found: list[Finding]) -> list[tuple[str, str, int, str, str]]:
    return [(f.rule_id, f.path.split("repo/", 1)[-1], f.line, f.what, f.fix) for f in found]


def _ca30_expected(
    rel: str, line: int, function: str, *parameters: str
) -> list[tuple[str, str, int, str, str]]:
    return [
        ("CA-30", rel, line, f"`{function}` takes the boolean parameter `{parameter}`", _CA30_FIX)
        for parameter in parameters
    ]


def _decide(parameters: str, keyword: str = "def") -> str:
    """`_ERROR_RULES` with a `decide` method taking `parameters` after self."""
    method = f"    {keyword} decide(self, {parameters}):\n        return str(self._limit)"
    return _ERROR_RULES.format(method=method)


@pytest.mark.parametrize(
    "parameters,flagged",
    [
        ("applier_error: Exception, run_was_cancelled: bool", ["run_was_cancelled"]),
        ("applier_error: Exception, run_was_cancelled: bool | None", ["run_was_cancelled"]),
        ("applier_error: Exception, run_was_cancelled: None | bool", ["run_was_cancelled"]),
        ("applier_error: Exception, run_was_cancelled: Optional[bool]", ["run_was_cancelled"]),
        ("applier_error: Exception, run_was_cancelled: typing.Optional[bool] = None", ["run_was_cancelled"]),
        ("applier_error, retry=True", ["retry"]),
        ("applier_error: Exception, strict: object = False", ["strict"]),
        ("applier_error: Exception, *, run_was_cancelled: bool", ["run_was_cancelled"]),
        ("applier_error: Exception, *, retry=False", ["retry"]),
        ("run_was_cancelled: bool, /, applier_error: Exception", ["run_was_cancelled"]),
        ("linked: bool, applier_error: Exception, *, refused: bool = False", ["linked", "refused"]),
        ("applier_error: Exception, *flags: bool, **switches: bool", ["*flags", "**switches"]),
    ],
)
def test_ca30_boolean_parameter_fails(tmp_path: Path, parameters: str, flagged: list[str]) -> None:
    """One finding per boolean parameter, at the `def` line, naming the method by its qualname."""
    found = run_all(_flags_tree(tmp_path, _decide(parameters)))
    assert _ca30_view(found) == _ca30_expected(
        "app/use_cases/error_rules.py", 9, "ErrorRules.decide", *flagged
    )


def test_ca30_async_def_fails(tmp_path: Path) -> None:
    source = _decide("applier_error: Exception, run_was_cancelled: bool", keyword="async def")
    assert _ca30_view(run_all(_flags_tree(tmp_path, source))) == _ca30_expected(
        "app/use_cases/error_rules.py", 9, "ErrorRules.decide", "run_was_cancelled"
    )


def test_ca30_module_level_function_constructor_and_protocol_stub_fail(tmp_path: Path) -> None:
    root = _flags_tree(
        tmp_path,
        "def decide(applier_error: Exception, run_was_cancelled: bool) -> str:\n"
        "    return str(applier_error)\n",
        "app/utils/decisions.py",
    )
    (root / "app" / "use_cases" / "ports" / "run_gate.py").write_text(
        "from typing import Protocol\n\n\nclass RunGate(Protocol):\n"
        "    def allow(self, run_was_cancelled: bool) -> str: ...\n"
    )
    (root / "app" / "use_cases" / "strict_rules.py").write_text(
        "class StrictRules:\n    def __init__(self, strict: bool) -> None:\n        self._strict = strict\n"
    )
    assert _ca30_view(run_all(root)) == [
        *_ca30_expected("app/use_cases/ports/run_gate.py", 5, "RunGate.allow", "run_was_cancelled"),
        *_ca30_expected("app/use_cases/strict_rules.py", 2, "StrictRules.__init__", "strict"),
        *_ca30_expected("app/utils/decisions.py", 1, "decide", "run_was_cancelled"),
    ]


@pytest.mark.parametrize(
    "method",
    [
        # a boolean result
        "    def holds(self) -> bool:\n        return self._limit > 0",
        # parameters that are not boolean: a list of them, an optional int, a None or 0 default
        "    def count(self, flags: list[bool], limit: int | None = None, start=0) -> int:\n"
        "        return len(flags)",
        # a parameter whose type is a function that takes a boolean
        "    def each(self, visit: Callable[[bool], None]) -> None:\n        visit(self._limit > 0)",
        # a closure and a lambda written inside the method
        "    def toggle(self) -> int:\n"
        "        def flip(open: bool, strict=True) -> bool:\n"
        "            return not open\n\n"
        "        pick = lambda strict=False: strict  # noqa: E731\n"
        "        return int(flip(pick()))",
        # a property setter
        "    @property\n    def strict(self) -> bool:\n        return self._limit > 0\n\n"
        "    @strict.setter\n    def strict(self, value: bool) -> None:\n        self._limit = int(value)",
        # an @overload stub
        "    @overload\n    def pick(self, strict: bool) -> str: ...\n\n"
        "    @typing.overload\n    def pick(self, strict: int) -> str: ...",
    ],
)
def test_ca30_shapes_that_are_not_flag_arguments_pass(tmp_path: Path, method: str) -> None:
    assert run_all(_flags_tree(tmp_path, _ERROR_RULES.format(method=method))) == []


def test_ca30_record_fields_pass(tmp_path: Path) -> None:
    source = (
        "from dataclasses import dataclass\n\n\n@dataclass(frozen=True)\nclass RunState:\n"
        "    cancelled: bool\n    linked: bool = False\n    refused: bool | None = None\n"
    )
    assert run_all(_flags_tree(tmp_path, source, "app/use_cases/run_state.py")) == []


def test_ca30_skips_generated_dirs(tmp_path: Path) -> None:
    source = "def query(game_id: str, strict: bool) -> str:\n    return game_id\n"
    root = _flags_tree(tmp_path, source, "app/infrastructure/providers/q.py")
    gen = root / "app" / "infrastructure" / "sqlc"
    gen.mkdir()
    (root / "app" / "infrastructure" / "providers" / "q.py").rename(gen / "queries.py")
    config = Config(generated_dirs=["infrastructure/sqlc"])
    assert MECHANICAL_CHECKS["CA-30"](Ctx(root, config)) == []
    assert _ca30_view(MECHANICAL_CHECKS["CA-30"](Ctx(root, Config())) or []) == _ca30_expected(
        "app/infrastructure/sqlc/queries.py", 1, "query", "strict"
    )


def test_ca30_on_by_default_and_ranked_s4() -> None:
    from arch_checks import SEVERITY

    assert Config().flag_argument_check is True
    assert SEVERITY["CA-30"] == "S4"


def test_ca30_switched_off_is_na(tmp_path: Path) -> None:
    import json

    root = _flags_tree(tmp_path, _decide("applier_error: Exception, run_was_cancelled: bool"))
    config = Config(flag_argument_check=False)
    assert MECHANICAL_CHECKS["CA-30"](Ctx(root, config)) is None
    assert run_all(root, config) == []
    overrides = tmp_path / "overrides.json"
    overrides.write_text(json.dumps({"flag_argument_check": False, "function_examples_check": False}))
    result = _run_cli("--root", str(root), "--config", str(overrides))
    assert result.returncode == 0
    assert "N/A   CA-30  switched off (Config.flag_argument_check is false)" in result.stdout
    assert "CA-30 no-flag-arguments" not in result.stdout
    overrides.write_text(json.dumps({"function_examples_check": False}))
    result = _run_cli("--root", str(root), "--config", str(overrides))
    assert result.returncode == 1
    assert "FAIL  CA-30 no-flag-arguments  app/use_cases/error_rules.py:9" in result.stdout
    assert "what: `ErrorRules.decide` takes the boolean parameter `run_was_cancelled`" in result.stdout


def test_ca30_exception_silences_one_function(tmp_path: Path) -> None:
    """A method that must keep its boolean parameter (an outside interface declares it) is listed
    in the exceptions with its reason and owner; the entry silences that method only."""
    method = (
        "    def decide(self, run_was_cancelled: bool) -> str:\n        return str(self._limit)\n\n"
        "    def allow(self, strict: bool) -> str:\n        return str(self._limit)"
    )
    exception = {
        "rule": "CA-30",
        "path": "app/use_cases/error_rules.py:ErrorRules.decide",
        "reason": "an outside interface declares decide(bool)",
        "owner": "selftest",
    }
    root = _flags_tree(tmp_path, _ERROR_RULES.format(method=method))
    found = run_all(root, Config(arch_exceptions=[exception]))
    assert _ca30_view(found) == _ca30_expected("app/use_cases/error_rules.py", 12, "ErrorRules.allow", "strict")
