#!/usr/bin/env python3
"""Clean Architecture checks for Python — stdlib only (ast, sys, pathlib, re, argparse, json,
subprocess: CA-24 shells out to `git` when it is on PATH).

Single source of truth for every mechanical CA-xx tripwire (`references/rules.md` in the
`clean-arch` skill). Runs standalone (`python3 arch_checks.py --root <repo>`) so it audits ANY
repo with nothing but a python3 interpreter — no import-linter, no project dependencies installed.

The layer/import-contract check (CA-01 and friends) is implemented here by walking `ast.Import` /
`ast.ImportFrom` nodes and classifying each imported module by which RING DIRECTORY it lives
under — it does not use or require `import-linter`.

Registration points (RP-1..RP-8, `references/enforcement-and-hooks.md`) all live in one place:
the `Config` block right below. Nothing else in this file is a registration point; every check
discovers code by globbing a ring directory.
"""

from __future__ import annotations

import argparse
import ast
import json
import re
import shutil
import subprocess
import sys
from dataclasses import dataclass, field, replace
from pathlib import Path
from typing import TypeGuard

# =====================================================================================
# Config — EVERY registration point lives here and nothing else does (RP-1..RP-8).
# Override any of it with `--config <json>` (same key names) for a repo whose layout differs.
# =====================================================================================


@dataclass
class Config:
    # RP-1: the source root and the ring registry. A directory appearing directly under
    # `src_root` that is not a key's `path` here (and not in `generated_dirs`) fails loudly —
    # see `check_rp1_ring_registry`.
    src_root: str = "app"
    root_package: str = "app"  # dotted import prefix for src_root, e.g. "app" or "src.app"
    arch_rings: dict[str, dict] = field(
        default_factory=lambda: {
            "utils": {"path": "utils", "rank": 0},
            "domain": {"path": "domain", "rank": 1},
            "use_cases": {"path": "use_cases", "rank": 2},
            "interfaces": {"path": "interfaces", "rank": 3},
            "infrastructure": {"path": "infrastructure", "rank": 3},
            "bootstrap": {"path": "bootstrap", "rank": 4},
        }
    )
    # rings at the same rank that may never import each other (CA-01).
    sibling_rings: list[list[str]] = field(default_factory=lambda: [["interfaces", "infrastructure"]])

    # RP-2 (global): third-party libs allowed in EVERY ring, utils included — merged into each
    # per-ring list below, so a `--config` that replaces `thirdparty_allow` keeps them. Each entry
    # must meet the four criteria in `references/enforcement-and-hooks.md` §Everywhere-allowed
    # libraries (user decision 2026-09-23). `pydantic_settings` is a different top-level module
    # and stays provider-only (CA-08).
    thirdparty_allow_everywhere: list[dict] = field(
        default_factory=lambda: [
            {
                "module": "pydantic",
                "reason": "validation + declarative records, any ring",
                "owner": "skill default",
            },
            {
                "module": "typing_extensions",
                "reason": "typing backports; annotations only, no runtime work",
                "owner": "skill default",
            },
            {
                "module": "attrs",
                "reason": "declarative immutable records; pure, no I/O",
                "owner": "skill default",
            },
            {
                "module": "attr",
                "reason": "attrs' legacy import name (`import attr`)",
                "owner": "skill default",
            },
        ]
    )

    # RP-2: per-ring third-party allow-list. Each entry: {"module": "...", "reason": "...", "owner": "..."}.
    # Empty by default — a new third-party import in a restricted ring is a registration point.
    thirdparty_allow: dict[str, list[dict]] = field(
        default_factory=lambda: {
            "domain": [],
            "use_cases": [],
            "interfaces": [
                {
                    "module": "fastapi",
                    "reason": "the web framework interfaces is allowed to speak",
                    "owner": "template",
                },
                {"module": "starlette", "reason": "fastapi's ASGI layer", "owner": "template"},
                {
                    "module": "pydantic",
                    "reason": "request/response models are declarative",
                    "owner": "template",
                },
            ],
            "infrastructure.repositories": [],
        }
    )

    # RP-3: tolerated exceptions. Each entry: {"rule": "CA-05", "path": "app/x.py[:Symbol]",
    # "reason": "...", "owner": "..."}. A `path` may be a file or "file:symbol"; matching is a
    # substring match against a finding's "path:symbol" key.
    arch_exceptions: list[dict] = field(default_factory=list)

    # RP-4: the ratchet baseline file (refactor mode only). Lines are "RULE-ID path[:symbol]",
    # no line numbers, `#`-comments allowed. Absent file = no ratchet in force (audit reports
    # every mechanical finding as FAIL).
    baseline_file: str = "arch-baseline.txt"

    # RP-5: the wiring module CA-15 scans for `await`/`async` and remote-compile calls.
    wiring_module: str = "app/bootstrap/container_builder.py"
    bootstrap_dir: str = "bootstrap"
    # CA-15: the feature-factory directory (relative to src_root) scanned like the wiring module.
    # Feature factories live here, never at the bootstrap root. Absent dir = nothing to scan.
    factories_dir: str = "bootstrap/factories"

    # RP-6: generated-code directories, exempt from every hand-written-code check, by directory.
    generated_dirs: list[str] = field(default_factory=list)

    # RP-8 / CA-22: infrastructure MECHANISM dirs (relative to src_root, e.g.
    # "infrastructure/write_behind"): tech-agnostic, stdlib-only code composed by repositories.
    # A file here satisfies CA-22's placement, but may import no first-party module outside utils/
    # (a mechanism knows no store, entity or port) and no third-party module outside
    # `thirdparty_allow_everywhere`; providers and generated code may not import it. Each entry
    # must sit strictly under infrastructure/, disjoint from providers_dir, repositories_dir,
    # generated dirs and the settings module. A declared dir that matches no file fails loudly.
    # Empty by default.
    mechanism_dirs: list[str] = field(default_factory=list)

    # The one free function CA-06 allow-lists besides utils/ and generated dirs.
    entrypoint: str = "app/main.py"
    entrypoint_function: str = "main"

    # Sub-ring paths used by several checks (relative to src_root).
    ports_dir: str = "use_cases/ports"
    providers_dir: str = "infrastructure/providers"
    repositories_dir: str = "infrastructure/repositories"

    # CA-08: the settings module (dotted, relative to root_package) and who may import it.
    settings_module: str = "app.infrastructure.settings"
    settings_allowed_rings: list[str] = field(default_factory=lambda: ["bootstrap"])
    # ring name is combined with a subpath check for infrastructure -> only providers/ may read it
    settings_allowed_infrastructure_subdir: str = "providers"

    # CA-09: service-locator spellings, zero allow-list by design.
    service_locator_patterns: list[str] = field(
        default_factory=lambda: [
            r"\bapp\.state\b",
            r"\.state\.container\b",
            r"\brequest\.app\b",
            r"\bcontainer\.get\(",
            r"\bctx\.Value\(",
            r"\bServiceLocator\b",
        ]
    )

    # CA-12/CA-13 scope.
    contract_owning_rings: list[str] = field(default_factory=lambda: ["domain", "use_cases", "bootstrap"])
    nullable_collaborator_rings: list[str] = field(
        default_factory=lambda: ["domain", "use_cases", "bootstrap", "interfaces"]
    )

    # CA-14: the provider/lifecycle method names the composition root may always call.
    lifecycle_methods: list[str] = field(default_factory=lambda: ["open", "aclose"])

    # CA-15: remote-compile call names banned under bootstrap/ (attribute-name match). Empty by
    # default — a project names its own (e.g. "from_glossary").
    remote_compile_names: list[str] = field(default_factory=list)

    # CA-16: interfaces may not import this module prefix directly.
    forbidden_from_interfaces: list[str] = field(default_factory=lambda: ["use_cases.ports"])

    # CA-18: only checked when a queries dir is configured — the project has opted in to SQL.
    queries_dir: str | None = None
    sql_keyword_pattern: str = r"\b(SELECT|INSERT\s+INTO|UPDATE|DELETE\s+FROM|CREATE\s+TABLE|WITH)\b"
    # CA-18 judges only a package that can run SQL: a directory in which some module imports a
    # library below (dotted prefixes, matched on a segment: "psycopg" covers "psycopg.rows", not
    # "psycopg_pool") or a module under `generated_dirs`. A project's config replaces the list:
    # keep the defaults it uses and add its own database library.
    sql_driver_imports: list[str] = field(
        default_factory=lambda: [
            "sqlite3",
            "psycopg",
            "psycopg2",
            "psycopg_pool",
            "asyncpg",
            "aiosqlite",
            "aiomysql",
            "pymysql",
            "MySQLdb",
            "mysql",
            "sqlalchemy",
        ]
    )

    # RP-7 / CA-23: the closed-world placement manifest. Each entry: {"glob": "app/…", "role":
    # "...", "class_names": "<regex>" | None}. Globs are relative to the REPO ROOT (they include
    # `src_root`); `*` never crosses `/`, `**` spans any depth (`app/**/__init__.py` also matches
    # `app/__init__.py`). First match wins, so list specific rows first; no catch-all rows
    # (`app/**/*.py`, `app/*.py`) — package-root files are listed by name. `class_names` must
    # fullmatch every public top-level class/type alias in a matching file; None = not
    # name-policed; `(?!)` = the file may hold no class. EMPTY by default: CA-23 then reports
    # N/A (an audit of a foreign repo never explodes). A project adopts it by filling this field
    # — the template does so with `PROJECT_PLACEMENTS` below (see `project_config()`).
    placements: list[dict] = field(default_factory=list)
    # CA-23: type-name suffixes banned everywhere once placements are adopted — a `*Driver` is a
    # DB/SDK client word, a `*Scheduler` hid a timer inside a use case (rules.md CA-17).
    banned_type_suffixes: list[str] = field(default_factory=lambda: ["Driver", "Scheduler"])

    # CA-24: the project build files (relative to the repo root) that must not be gitignored
    # beside every hand-written source file; a listed file that does not exist is skipped.
    build_files: list[str] = field(default_factory=lambda: ["pyproject.toml", "uv.lock", "Dockerfile"])

    # CA-25: `not (<and/or>)` is a finding. On by default; False reports CA-25 N/A.
    negated_compound_check: bool = True

    # CA-26: every module-level function and method carries an `Example:` doctest block (a call
    # with its args + kwargs and a sample return). On by default; False reports CA-26 N/A.
    function_examples_check: bool = True

    # CA-30: every boolean parameter of a module-level function or method is a finding (a `bool`
    # annotation, optional or not, or a literal True/False default). On by default; False reports
    # CA-30 N/A.
    flag_argument_check: bool = True


# CA-23 name patterns reused by several PROJECT_PLACEMENTS rows.
NO_CLASSES = r"(?!)"
# Values (entities): any PascalCase name that does not read as an adapter or trigger.
NOT_AN_ADAPTER = r"(?!\w*(Provider|Repository|Handler|Timer|Consumer|Guard|Mapper)$)[A-Z]\w*"
# Ports name the abstraction (`GreetingStore`), never an implementation role. Adopters prepend
# their tech prefixes as a lookahead, e.g. `(?!Postgres|OpenSearch|Redis)`, so a port named for
# its technology (`PostgresGreetingStore`) fails too.
PORT_NAME = r"(?!\w*(Provider|Handler|Timer|Consumer|Guard|Mapper)$)[A-Z]\w*"
# Pure policies under `use_cases/<feature>/policies/`: named for their role noun. A new role noun
# (`Fuser`, `Builder`, `Validator`, `Rules`…) is added here deliberately, in review.
POLICY_NAME = r"\w+(Renderer)"
# Feature interactors under `use_cases/<feature>/`: named verb-first. A new verb (or `\w+Coordinator`
# for a stateful interactor with several entry methods) is added here deliberately, in review.
INTERACTOR_NAME = r"(Create)\w+"

# RP-7: this project's placement manifest (CA-23). Every hand-written file under `src_root` must
# match a row; a new KIND of file needs a new row here (and a row in ARCHITECTURE.md "Where does
# new code go") in the same change. No row fits -> STOP and ask; never widen a row to pass.
PROJECT_PLACEMENTS: list[dict] = [
    {"glob": "app/**/__init__.py", "role": "package marker", "class_names": NO_CLASSES},
    {"glob": "app/main.py", "role": "process entry point: main()", "class_names": NO_CLASSES},
    {
        "glob": "app/utils/saga.py",
        "role": "saga runner (generic control flow, CA-28)",
        "class_names": r"Saga\w*|RetryPolicy",
    },
    {"glob": "app/utils/*.py", "role": "stdlib-only helper functions", "class_names": NO_CLASSES},
    {"glob": "app/domain/entities/*.py", "role": "entities and value objects", "class_names": NOT_AN_ADAPTER},
    {
        "glob": "app/use_cases/dto/*.py",
        "role": "what handlers get back",
        "class_names": r"\w+(Request|Response|Dto)",
    },
    {
        "glob": "app/use_cases/ports/*.py",
        "role": "port Protocols + crossing records + Null Objects",
        "class_names": PORT_NAME,
    },
    {
        "glob": "app/use_cases/*/policies/*.py",
        "role": "a feature's pure policies (no IO), composed by its interactors",
        "class_names": POLICY_NAME,
    },
    {"glob": "app/use_cases/*/*.py", "role": "a feature's interactors", "class_names": INTERACTOR_NAME},
    {
        "glob": "app/interfaces/http/handlers/*.py",
        "role": "route-owning handlers + Handler protocol + request models",
        "class_names": r"\w*Handler|\w+Request",
    },
    {"glob": "app/infrastructure/settings.py", "role": "the one Settings", "class_names": r"Settings"},
    {
        "glob": "app/infrastructure/providers/*/*_provider.py",
        "role": "service lifecycle owner",
        "class_names": r"\w+Provider",
    },
    {
        "glob": "app/infrastructure/repositories/*/*_repository.py",
        "role": "port over a provider",
        "class_names": r"\w+Repository",
    },
    {
        "glob": "app/bootstrap/container.py",
        "role": "runtime bag + lifecycle",
        "class_names": r"Container|Lifecycle",
    },
    {
        "glob": "app/bootstrap/container_builder.py",
        "role": "graph wiring",
        "class_names": r"ContainerBuilder",
    },
    {"glob": "app/bootstrap/server.py", "role": "web app + server lifespan", "class_names": r"Server"},
]

# The repo root this copy of arch_checks.py belongs to (`<root>/tests/architecture/arch_checks.py`).
OWN_PROJECT_ROOT = Path(__file__).resolve().parents[2]


def project_config() -> Config:
    """This project's own Config: the defaults plus its placement manifest. The pytest wrapper
    uses it; the CLI uses it only when `--root` is this project (a foreign repo gets `Config()`)."""
    return Config(placements=list(PROJECT_PLACEMENTS))


DEFAULT_CONFIG = Config()

# =====================================================================================
# Finding + context plumbing
# =====================================================================================


@dataclass(frozen=True)
class Finding:
    rule_id: str
    name: str
    path: str  # POSIX-relative to repo root
    line: int
    what: str
    fix: str
    symbol: str = ""  # optional stable token for baseline/exception keys, e.g. a class/function name

    @property
    def key(self) -> str:
        """`RULE-ID path[:symbol]` — the exact baseline-entry / exception-match shape."""
        return f"{self.rule_id} {self.path}:{self.symbol}" if self.symbol else f"{self.rule_id} {self.path}"


STDLIB = set(sys.stdlib_module_names) | {"__future__"}


class Ctx:
    """Parses every hand-written `*.py` file under `src_root` ONCE and answers the small set of
    questions every check needs: which ring a path/module belongs to, its parsed AST, its import
    edges. Generated dirs and `__pycache__` are excluded everywhere."""

    def __init__(self, repo_root: Path, config: Config) -> None:
        self.repo_root = repo_root
        self.config = config
        self.src_root = repo_root / config.src_root
        self._trees: dict[Path, ast.Module] = {}
        self._files: list[Path] | None = None

    def allowed_thirdparty(self, ring: str) -> set[str]:
        """Top-level modules `ring` may import: its own RP-2 list plus the everywhere list."""
        entries = self.config.thirdparty_allow.get(ring, []) + self.config.thirdparty_allow_everywhere
        return {e["module"] for e in entries}

    # ---- discovery ----

    def py_files(self) -> list[Path]:
        if self._files is None:
            files = []
            for path in sorted(self.src_root.rglob("*.py")):
                rel = path.relative_to(self.src_root).as_posix()
                if "__pycache__" in rel:
                    continue
                if any(rel == d or rel.startswith(d + "/") for d in self.config.generated_dirs):
                    continue
                files.append(path)
            self._files = files
        return self._files

    def tree(self, path: Path) -> ast.Module:
        if path not in self._trees:
            self._trees[path] = ast.parse(path.read_text(encoding="utf-8"), filename=str(path))
        return self._trees[path]

    def relpath(self, path: Path) -> str:
        return path.relative_to(self.repo_root).as_posix()

    def package_of(self, path: Path) -> str:
        """Dotted package a file's relative imports resolve against; `__init__.py` is its own."""
        parts = path.relative_to(self.src_root).parent.parts
        return ".".join([self.config.root_package, *parts])

    def imports(self, path: Path) -> list[ImportEdge]:
        """`collect_imports` for one source file, relative imports resolved."""
        return collect_imports(self.tree(path), self.package_of(path))

    # ---- ring classification ----

    def ring_of_path(self, path: Path) -> str:
        rel = path.relative_to(self.src_root).parts
        if len(rel) <= 1:
            return "__entrypoint__" if path.as_posix().endswith(self.config.entrypoint) else "__toplevel__"
        top = rel[0]
        for ring_name, cfg in self.config.arch_rings.items():
            if top == cfg["path"].split("/")[0]:
                return ring_name
        return "__unregistered__"

    def ring_of_module(self, module: str) -> str | None:
        """Ring for a DOTTED MODULE STRING, or None when it is not a project import at all."""
        root = self.config.root_package
        if module != root and not module.startswith(root + "."):
            return None
        rest = module[len(root) :].lstrip(".")
        if not rest:
            return "__root__"
        top = rest.split(".")[0]
        for ring_name, cfg in self.config.arch_rings.items():
            if top == cfg["path"].split("/")[0]:
                return ring_name
        return "__unregistered__"

    def rank(self, ring: str) -> int | None:
        cfg = self.config.arch_rings.get(ring)
        return cfg["rank"] if cfg else None

    def is_sibling_pair(self, a: str, b: str) -> bool:
        return any({a, b} == set(pair) for pair in self.config.sibling_rings)

    def subpath(self, *parts: str) -> str:
        return "/".join(parts)


# =====================================================================================
# Import edges (shared by CA-01, CA-02, CA-03, CA-04, CA-07, CA-08, CA-16, CA-21)
# =====================================================================================


@dataclass(frozen=True)
class ImportEdge:
    module: str
    lineno: int
    type_only: bool


def collect_imports(tree: ast.Module, package: str | None = None) -> list[ImportEdge]:
    """Direct imports only (no transitive resolution — matches `exclude_type_checking_imports`
    plus a direct-edge scan, same shape import-linter's `layers`/`forbidden` contracts check).
    `package` is the importing file's dotted package (`Ctx.package_of`); relative imports resolve
    against it (`from ..x import Y` -> `<parent>.x`; `from .. import a, b` -> one edge per alias,
    `<parent>.a`). Without `package`, or when a relative import climbs above the top package, the
    relative import is dropped."""
    type_checking_ids: set[int] = set()
    for node in ast.walk(tree):
        if isinstance(node, ast.If):
            test = node.test
            name = test.id if isinstance(test, ast.Name) else getattr(test, "attr", None)
            if name == "TYPE_CHECKING":
                for sub in ast.walk(node):
                    type_checking_ids.add(id(sub))

    edges: list[ImportEdge] = []
    for node in ast.walk(tree):
        type_only = id(node) in type_checking_ids
        if isinstance(node, ast.Import):
            for alias in node.names:
                edges.append(ImportEdge(alias.name, node.lineno, type_only))
        elif isinstance(node, ast.ImportFrom):
            if not node.level:
                if node.module:
                    edges.append(ImportEdge(node.module, node.lineno, type_only))
                continue
            base = _relative_base(package, node.level)
            if base is None:
                continue
            if node.module:
                edges.append(ImportEdge(f"{base}.{node.module}", node.lineno, type_only))
            else:
                edges += [ImportEdge(f"{base}.{alias.name}", node.lineno, type_only) for alias in node.names]
    return edges


def _relative_base(package: str | None, level: int) -> str | None:
    """The package a level-`level` relative import starts from, or None when unknown or above
    the top package."""
    if not package:
        return None
    parts = package.split(".")
    if level - 1 >= len(parts):
        return None
    return ".".join(parts[: len(parts) - (level - 1)])


def is_stdlib(module: str) -> bool:
    return module.split(".")[0] in STDLIB


# =====================================================================================
# CA-01 dependency-rule
# =====================================================================================


def check_ca_01(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        src_ring = ctx.ring_of_path(path)
        if ctx.rank(src_ring) is None:
            continue
        for edge in ctx.imports(path):
            if edge.type_only:
                continue
            tgt_ring = ctx.ring_of_module(edge.module)
            if tgt_ring is None or ctx.rank(tgt_ring) is None or tgt_ring == src_ring:
                continue
            if ctx.is_sibling_pair(src_ring, tgt_ring):
                what = (
                    f"imports `{edge.module}` — {src_ring} and {tgt_ring} are siblings, "
                    "neither may import the other"
                )
            elif ctx.rank(tgt_ring) > ctx.rank(src_ring):
                what = (
                    f"imports `{edge.module}` — {src_ring} (ring {ctx.rank(src_ring)}) may not "
                    f"import outer ring {tgt_ring} (ring {ctx.rank(tgt_ring)})"
                )
            else:
                continue
            findings.append(
                Finding(
                    "CA-01",
                    "dependency-rule",
                    ctx.relpath(path),
                    edge.lineno,
                    what,
                    "declare a port in use_cases/ports/ from the call site's needs, implement it "
                    "in infrastructure/repositories/, inject it (CA-04/CA-05)",
                    symbol=path.stem,
                )
            )
    return findings


# =====================================================================================
# CA-02 framework-free-core
# =====================================================================================


def check_ca_02(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        ring = ctx.ring_of_path(path)
        if ring not in ("domain", "use_cases"):
            continue
        allow = ctx.allowed_thirdparty(ring)
        for edge in ctx.imports(path):
            # TYPE_CHECKING imports count: a driver type in a port signature (a transaction
            # session) couples the core to the driver without any runtime edge (CA-27).
            if ctx.ring_of_module(edge.module) is not None:
                continue
            top = edge.module.split(".")[0]
            if is_stdlib(top) or top in allow:
                continue
            findings.append(
                Finding(
                    "CA-02",
                    "framework-free-core",
                    ctx.relpath(path),
                    edge.lineno,
                    f"{ring} imports third-party `{top}`",
                    f"translate at the adapter, or add `{top}` to the {ring} allow-list with a reason (RP-2)",
                    symbol=path.stem,
                )
            )
    return findings


# =====================================================================================
# CA-03 utils-at-the-bottom
# =====================================================================================


def check_ca_03(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        if ctx.ring_of_path(path) != "utils":
            continue
        # stdlib + the everywhere list only; utils has no per-ring list (CA-03).
        allow = {e["module"] for e in ctx.config.thirdparty_allow_everywhere}
        for edge in ctx.imports(path):
            if edge.type_only:
                continue
            top = edge.module.split(".")[0]
            if is_stdlib(top) or top in allow:
                continue
            findings.append(
                Finding(
                    "CA-03",
                    "utils-at-the-bottom",
                    ctx.relpath(path),
                    edge.lineno,
                    f"utils imports `{edge.module}`",
                    "move this helper's dependency out, or move the helper out of utils/ if it needs "
                    "a project type",
                    symbol=path.stem,
                )
            )
    return findings


# =====================================================================================
# CA-04 ports-owned-inward (mechanical subset: use_cases never imports infrastructure directly)
# =====================================================================================


def check_ca_04(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        if ctx.ring_of_path(path) != "use_cases":
            continue
        for edge in ctx.imports(path):
            if edge.type_only:
                continue
            if ctx.ring_of_module(edge.module) == "infrastructure":
                findings.append(
                    Finding(
                        "CA-04",
                        "ports-owned-inward",
                        ctx.relpath(path),
                        edge.lineno,
                        f"use_cases imports infrastructure module `{edge.module}` directly",
                        "declare/extend a port in use_cases/ports/ and depend on that instead",
                        symbol=path.stem,
                    )
                )
    return findings


# =====================================================================================
# CA-05 constructor-injection
# =====================================================================================

_DECLARATIVE_ROOTS = frozenset(
    {
        "BaseModel",
        "BaseSettings",
        "Protocol",
        "TypedDict",
        "NamedTuple",
        "Enum",
        "IntEnum",
        "StrEnum",
        "Flag",
        "IntFlag",
        "Exception",
        "RuntimeError",
        "ValueError",
    }
)


def _is_dataclass_decorated(cls: ast.ClassDef) -> bool:
    for dec in cls.decorator_list:
        target = dec.func if isinstance(dec, ast.Call) else dec
        if isinstance(target, ast.Name) and target.id == "dataclass":
            return True
        if isinstance(target, ast.Attribute) and target.attr == "dataclass":
            return True
    return False


def _base_root(expr: ast.expr) -> str | None:
    """The class name a base expression names: `Protocol[T]` -> `Protocol`,
    `typing.Protocol` -> `Protocol`; None for anything else."""
    if isinstance(expr, ast.Subscript):
        return _base_root(expr.value)
    if isinstance(expr, ast.Attribute):
        return expr.attr
    if isinstance(expr, ast.Name):
        return expr.id
    return None


def _base_names(cls: ast.ClassDef) -> list[str]:
    return [name for name in map(_base_root, cls.bases) if name is not None]


def _is_protocol(cls: ast.ClassDef) -> bool:
    return "Protocol" in _base_names(cls)


def _has_init(cls: ast.ClassDef) -> bool:
    return any(isinstance(m, ast.FunctionDef) and m.name == "__init__" for m in cls.body)


def _is_allow_listed_root(name: str) -> bool:
    return name in _DECLARATIVE_ROOTS or name.endswith("Error")


def check_ca_05(ctx: Ctx) -> list[Finding]:
    bases_by_name: dict[str, list[str]] = {}
    classes: list[tuple[Path, ast.ClassDef]] = []
    for path in ctx.py_files():
        for node in ast.walk(ctx.tree(path)):
            if isinstance(node, ast.ClassDef):
                bases_by_name[node.name] = _base_names(node)
                classes.append((path, node))

    def inherits_allow_listed(name: str, seen: set[str]) -> bool:
        if name in seen:
            return False
        seen.add(name)
        if _is_allow_listed_root(name):
            return True
        return any(inherits_allow_listed(b, seen) for b in bases_by_name.get(name, ()))

    findings = []
    for path, cls in classes:
        if _has_init(cls) or _is_dataclass_decorated(cls):
            continue
        if any(inherits_allow_listed(b, set()) for b in _base_names(cls)):
            continue
        findings.append(
            Finding(
                "CA-05",
                "constructor-injection",
                ctx.relpath(path),
                cls.lineno,
                f"class `{cls.name}` has no constructor and is not declarative",
                "add every collaborator as an __init__ parameter, or mark it declarative "
                "(dataclass/Protocol/exception)",
                symbol=cls.name,
            )
        )
    return findings


# =====================================================================================
# CA-06 no-free-functions
# =====================================================================================


def check_ca_06(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        ring = ctx.ring_of_path(path)
        if ring == "utils":
            continue
        is_entrypoint = path.as_posix().endswith(ctx.config.entrypoint)
        for node in ctx.tree(path).body:
            if not isinstance(node, ast.FunctionDef | ast.AsyncFunctionDef):
                continue
            if is_entrypoint and node.name == ctx.config.entrypoint_function:
                continue
            findings.append(
                Finding(
                    "CA-06",
                    "no-free-functions",
                    ctx.relpath(path),
                    node.lineno,
                    f"module-level function `{node.name}`",
                    "fold into the owning class as a method, or move pure logic to utils/<category>",
                    symbol=node.name,
                )
            )
    return findings


# =====================================================================================
# CA-07 providers-and-repositories
# =====================================================================================


def _repository_group_of_path(ctx: Ctx, path: Path) -> str | None:
    """The `repositories_dir` sub-package (store) a file sits in; None for a file directly in it
    (root files belong to no store — they are shared)."""
    parts = path.relative_to(ctx.src_root / ctx.config.repositories_dir).parts
    return parts[0] if len(parts) > 1 else None


def _repository_group_of_module(ctx: Ctx, module: str) -> str | None:
    """The `repositories_dir` sub-package (store) a dotted module lives in; None for the package
    itself, a module file directly in it, or a module not under it."""
    package = ctx.config.root_package + "." + ctx.config.repositories_dir.replace("/", ".")
    if not module.startswith(package + "."):
        return None
    first = module[len(package) + 1 :].split(".")[0]
    if (ctx.src_root / ctx.config.repositories_dir / first).is_dir():
        return first
    return None


def _ca07_sibling_repository_findings(ctx: Ctx, path: Path) -> list[Finding]:
    """A repository never imports a sibling repository (type-only imports included): a file in
    `repositories_dir/<a>/` importing a module in `repositories_dir/<b>/`, b != a. Files directly
    in `repositories_dir` belong to no store and are never flagged in either direction."""
    own = _repository_group_of_path(ctx, path)
    if own is None:
        return []
    findings = []
    for edge in ctx.imports(path):
        target = _repository_group_of_module(ctx, edge.module)
        if target is None or target == own:
            continue
        findings.append(
            Finding(
                "CA-07",
                "providers-and-repositories",
                ctx.relpath(path),
                edge.lineno,
                f"repository `{own}` imports sibling repository `{target}`",
                "needing another store's capability → a narrow Protocol owned by the consumer, "
                "satisfied structurally by the concrete repository, wired in bootstrap",
                symbol=path.stem,
            )
        )
    return findings


def check_ca_07(ctx: Ctx) -> list[Finding]:
    findings = []
    providers_prefix = ctx.config.providers_dir + "/"
    repositories_prefix = ctx.config.repositories_dir + "/"
    repo_module_prefix = ctx.config.root_package + "." + ctx.config.repositories_dir.replace("/", ".")
    allow = ctx.allowed_thirdparty("infrastructure.repositories")

    for path in ctx.py_files():
        rel = path.relative_to(ctx.src_root).as_posix()
        if rel.startswith(providers_prefix):
            for edge in ctx.imports(path):
                if edge.type_only:
                    continue
                if edge.module == repo_module_prefix.rstrip(".") or edge.module.startswith(
                    repo_module_prefix
                ):
                    findings.append(
                        Finding(
                            "CA-07",
                            "providers-and-repositories",
                            ctx.relpath(path),
                            edge.lineno,
                            f"a provider imports a repository (`{edge.module}`)",
                            "repositories sit on providers, never the reverse — invert the dependency",
                            symbol=path.stem,
                        )
                    )
        elif rel.startswith(repositories_prefix):
            findings += _ca07_sibling_repository_findings(ctx, path)
            for edge in ctx.imports(path):
                if edge.type_only or ctx.ring_of_module(edge.module) is not None:
                    continue
                top = edge.module.split(".")[0]
                if is_stdlib(top) or top in allow:
                    continue
                findings.append(
                    Finding(
                        "CA-07",
                        "providers-and-repositories",
                        ctx.relpath(path),
                        edge.lineno,
                        f"repository imports third-party `{top}` directly",
                        f"move `{top}` behind a provider, or add it to the repositories allow-list (RP-2)",
                        symbol=path.stem,
                    )
                )

    # The rule's Fix text covers BOTH repositories and interfaces ("repositories and interfaces
    # allowed only stdlib + project + allow-list"). interfaces' own allow-list is a SEPARATE key
    # (`thirdparty_allow["interfaces"]`, distinct from CA-02's domain/use_cases lists) so a web
    # framework can be allow-listed for interfaces without opening domain/use_cases to it too.
    interfaces_allow = ctx.allowed_thirdparty("interfaces")
    for path in ctx.py_files():
        if ctx.ring_of_path(path) != "interfaces":
            continue
        for edge in ctx.imports(path):
            if edge.type_only or ctx.ring_of_module(edge.module) is not None:
                continue
            top = edge.module.split(".")[0]
            if is_stdlib(top) or top in interfaces_allow:
                continue
            findings.append(
                Finding(
                    "CA-07",
                    "providers-and-repositories",
                    ctx.relpath(path),
                    edge.lineno,
                    f"interfaces imports third-party `{top}` directly",
                    "add it to the interfaces allow-list with a reason (RP-2), or move it behind a port",
                    symbol=path.stem,
                )
            )
    return findings


# =====================================================================================
# CA-08 config-as-values
# =====================================================================================


def check_ca_08(ctx: Ctx) -> list[Finding]:
    findings = []
    settings_mod = ctx.config.settings_module
    settings_file = ctx.repo_root / (settings_mod.replace(".", "/") + ".py")
    for path in ctx.py_files():
        if path == settings_file:
            continue
        ring = ctx.ring_of_path(path)
        rel = path.relative_to(ctx.src_root).as_posix()
        allowed = (
            ring == "__entrypoint__"
            or ring in ctx.config.settings_allowed_rings
            or (ring == "infrastructure" and rel.startswith(ctx.config.providers_dir + "/"))
        )
        if allowed:
            continue
        for edge in ctx.imports(path):
            if edge.type_only:
                continue
            if edge.module == settings_mod or edge.module.startswith(settings_mod + "."):
                findings.append(
                    Finding(
                        "CA-08",
                        "config-as-values",
                        ctx.relpath(path),
                        edge.lineno,
                        f"imports the settings module `{edge.module}` outside providers/bootstrap/main",
                        "pass an immutable config record from use_cases/config instead",
                        symbol=path.stem,
                    )
                )
    return findings


# =====================================================================================
# CA-09 no-service-locator
# =====================================================================================


def check_ca_09(ctx: Ctx) -> list[Finding]:
    patterns = [re.compile(p) for p in ctx.config.service_locator_patterns]
    findings = []
    for path in ctx.py_files():
        for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), start=1):
            for pattern in patterns:
                if pattern.search(line):
                    findings.append(
                        Finding(
                            "CA-09",
                            "no-service-locator",
                            ctx.relpath(path),
                            lineno,
                            f"service-locator shape: {line.strip()}",
                            "build the component with its collaborators through the constructor instead",
                            symbol=path.stem,
                        )
                    )
    return findings


# =====================================================================================
# CA-10 fail-loud-boot
# =====================================================================================

_IMPORT_GUARD = re.compile(r"^\s*except\s+ImportError\b")


def check_ca_10(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), start=1):
            if _IMPORT_GUARD.match(line):
                findings.append(
                    Finding(
                        "CA-10",
                        "fail-loud-boot",
                        ctx.relpath(path),
                        lineno,
                        line.strip(),
                        "delete the guard in the same change that lands the module",
                        symbol=path.stem,
                    )
                )
    return findings


# =====================================================================================
# CA-11 named-port-shapes
# =====================================================================================


def _tuple_annotations(node: ast.AST) -> bool:
    return any(
        isinstance(sub, ast.Subscript) and isinstance(sub.value, ast.Name) and sub.value.id == "tuple"
        for sub in ast.walk(node)
    )


def check_ca_11(ctx: Ctx) -> list[Finding]:
    ports_path = ctx.src_root / ctx.config.ports_dir
    findings = []
    if not ports_path.is_dir():
        return findings
    for path in sorted(ports_path.rglob("*.py")):
        if path.name == "__init__.py":
            continue
        for cls in ctx.tree(path).body:
            if not isinstance(cls, ast.ClassDef):
                continue
            if not _is_protocol(cls):
                continue
            for method in cls.body:
                if not isinstance(method, ast.FunctionDef | ast.AsyncFunctionDef):
                    continue
                args = method.args
                annotations = [
                    method.returns,
                    *(a.annotation for a in [*args.posonlyargs, *args.args, *args.kwonlyargs]),
                ]
                if any(a is not None and _tuple_annotations(a) for a in annotations):
                    findings.append(
                        Finding(
                            "CA-11",
                            "named-port-shapes",
                            ctx.relpath(path),
                            method.lineno,
                            f"{cls.name}.{method.name} takes or returns a bare tuple",
                            "name the shape as a frozen dataclass beside the port",
                            symbol=f"{cls.name}.{method.name}",
                        )
                    )
    return findings


# =====================================================================================
# CA-12 read-ports-directly
# =====================================================================================


def _is_getattr_with_default(node: ast.AST) -> TypeGuard[ast.Call]:
    """`getattr(obj, name, default)` spelled as the bare builtin."""
    return (
        isinstance(node, ast.Call)
        and len(node.args) == 3
        and isinstance(node.func, ast.Name)
        and node.func.id == "getattr"
    )


def check_ca_12(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        if ctx.ring_of_path(path) not in ctx.config.contract_owning_rings:
            continue
        for node in ast.walk(ctx.tree(path)):
            if not _is_getattr_with_default(node):
                continue
            name_arg = node.args[1]
            if isinstance(name_arg, ast.Constant) and isinstance(name_arg.value, str):
                findings.append(
                    Finding(
                        "CA-12",
                        "read-ports-directly",
                        ctx.relpath(path),
                        node.lineno,
                        f"getattr(..., {name_arg.value!r}, ...)",
                        "declare the member on the port and read it directly",
                        symbol=path.stem,
                    )
                )
    return findings


# =====================================================================================
# CA-13 null-object-not-null
# =====================================================================================


def _is_nullable(annotation: ast.AST) -> bool:
    for node in ast.walk(annotation):
        if isinstance(node, ast.BinOp) and isinstance(node.op, ast.BitOr):
            if any(isinstance(side, ast.Constant) and side.value is None for side in (node.left, node.right)):
                return True
        if isinstance(node, ast.Subscript):
            target = node.value
            if isinstance(target, ast.Name) and target.id == "Optional":
                return True
            if isinstance(target, ast.Attribute) and target.attr == "Optional":
                return True
    return False


def check_ca_13(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        if ctx.ring_of_path(path) not in ctx.config.nullable_collaborator_rings:
            continue
        for cls in ast.walk(ctx.tree(path)):
            if not isinstance(cls, ast.ClassDef):
                continue
            for member in cls.body:
                if not isinstance(member, ast.FunctionDef) or member.name != "__init__":
                    continue
                args = member.args
                for arg in [*args.posonlyargs, *args.args, *args.kwonlyargs]:
                    if arg.annotation is not None and _is_nullable(arg.annotation):
                        findings.append(
                            Finding(
                                "CA-13",
                                "null-object-not-null",
                                ctx.relpath(path),
                                member.lineno,
                                f"{cls.name}.__init__({arg.arg}: {ast.unparse(arg.annotation)})",
                                "ship a Null Object beside the port; read the switch once in the "
                                "composition root",
                                symbol=f"{cls.name}.__init__",
                            )
                        )
    return findings


# =====================================================================================
# CA-14 probe-through-ports
# =====================================================================================


def _port_declared_names(path: Path) -> set[str]:
    names: set[str] = set()
    for cls in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
        if not isinstance(cls, ast.ClassDef):
            continue
        is_protocol = _is_protocol(cls)
        for member in cls.body:
            if isinstance(member, ast.FunctionDef | ast.AsyncFunctionDef) and not member.name.startswith("_"):
                names.add(member.name)
            elif is_protocol and isinstance(member, ast.AnnAssign):
                target = member.target
                if isinstance(target, ast.Name) and not target.id.startswith("_"):
                    names.add(target.id)
    return names


def _provider_work_methods(ctx: Ctx) -> set[str]:
    providers_path = ctx.src_root / ctx.config.providers_dir
    providers: set[str] = set()
    if providers_path.is_dir():
        for path in sorted(providers_path.rglob("*.py")):
            for cls in ast.walk(ctx.tree(path)):
                if isinstance(cls, ast.ClassDef) and cls.name.endswith("Provider"):
                    for member in cls.body:
                        if isinstance(
                            member, ast.FunctionDef | ast.AsyncFunctionDef
                        ) and not member.name.startswith("_"):
                            providers.add(member.name)
    ports_path = ctx.src_root / ctx.config.ports_dir
    ports: set[str] = set()
    if ports_path.is_dir():
        for path in sorted(ports_path.rglob("*.py")):
            ports |= _port_declared_names(path)
    return providers - ports - set(ctx.config.lifecycle_methods)


def check_ca_14(ctx: Ctx) -> list[Finding]:
    guarded = _provider_work_methods(ctx)
    if not guarded:
        return []
    bootstrap_path = ctx.src_root / ctx.config.bootstrap_dir
    findings = []
    for path in sorted(bootstrap_path.rglob("*.py")) if bootstrap_path.is_dir() else []:
        for node in ast.walk(ctx.tree(path)):
            if (
                isinstance(node, ast.Call)
                and isinstance(node.func, ast.Attribute)
                and node.func.attr in guarded
            ):
                findings.append(
                    Finding(
                        "CA-14",
                        "probe-through-ports",
                        ctx.relpath(path),
                        node.lineno,
                        f".{node.func.attr}() called past its port",
                        "ask the port the use cases ask, or add the question to it",
                        symbol=f"{path.stem}.{node.func.attr}",
                    )
                )
    return findings


# =====================================================================================
# CA-15 composition-root-wires
# =====================================================================================


def _wiring_file_findings(ctx: Ctx, path: Path, fix: str) -> list[Finding]:
    """CA-15 `await`/`async def` findings in one wiring file; `fix` is the finding's fix text."""
    lines = path.read_text(encoding="utf-8").splitlines()
    return [
        Finding(
            "CA-15",
            "composition-root-wires",
            ctx.relpath(path),
            node.lineno,
            lines[node.lineno - 1].strip(),
            fix,
            symbol="wire" if path == ctx.repo_root / ctx.config.wiring_module else path.stem,
        )
        for node in ast.walk(ctx.tree(path))
        if isinstance(node, ast.Await | ast.AsyncFunctionDef)
    ]


def check_ca_15(ctx: Ctx) -> list[Finding]:
    findings = []
    wiring_path = ctx.repo_root / ctx.config.wiring_module
    if wiring_path.is_file():
        findings += _wiring_file_findings(
            ctx, wiring_path, "move the await to Container.start(); wire() constructs only"
        )
    factories_path = ctx.src_root / ctx.config.factories_dir
    for path in sorted(factories_path.rglob("*.py")) if factories_path.is_dir() else []:
        findings += _wiring_file_findings(
            ctx,
            path,
            "a factory constructs only: move the await into an interactor (orchestration)"
            " or Container.start() (lifecycle)",
        )
    if ctx.config.remote_compile_names:
        bootstrap_path = ctx.src_root / ctx.config.bootstrap_dir
        for path in sorted(bootstrap_path.rglob("*.py")) if bootstrap_path.is_dir() else []:
            for node in ast.walk(ctx.tree(path)):
                if isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute):
                    if node.func.attr in ctx.config.remote_compile_names:
                        findings.append(
                            Finding(
                                "CA-15",
                                "composition-root-wires",
                                ctx.relpath(path),
                                node.lineno,
                                f"{ast.unparse(node.func)}(...) compiles a remote document during wiring",
                                "put it behind a port that can be asked again (with a TTL)",
                                symbol=path.stem,
                            )
                        )
    return findings


# =====================================================================================
# CA-16 handlers-take-interactors
# =====================================================================================


def check_ca_16(ctx: Ctx) -> list[Finding]:
    findings = []
    forbidden = [ctx.config.root_package + "." + m for m in ctx.config.forbidden_from_interfaces]
    for path in ctx.py_files():
        if ctx.ring_of_path(path) != "interfaces":
            continue
        for edge in ctx.imports(path):
            if edge.type_only:
                continue
            if any(edge.module == m or edge.module.startswith(m + ".") for m in forbidden):
                findings.append(
                    Finding(
                        "CA-16",
                        "handlers-take-interactors",
                        ctx.relpath(path),
                        edge.lineno,
                        f"interfaces imports `{edge.module}` directly",
                        "depend on the interactor; add the missing use case if the port answer "
                        "isn't there yet",
                        symbol=path.stem,
                    )
                )
    return findings


# =====================================================================================
# CA-17 triggers-outside-use-cases
# =====================================================================================


_SLEEP_CALLEE_NAMES = frozenset({"sleep"})


class _LoopWaitFinder(ast.NodeVisitor):
    """Whether an infinite-form loop's OWN body waits on the clock or the world: any `await`
    expression, an `async for`/`async with`, or a call whose callee name is `sleep` (`time.sleep`,
    `asyncio.sleep`, a bare `sleep(...)`). Overriding the nested function/lambda visitors as
    no-ops (rather than calling `generic_visit`) is what stops a wait inside a callback the loop
    merely SCHEDULES from counting as the loop itself waiting — nested `while`/`for` loops in the
    SAME function are still scanned, since a wait one loop down is still this frame waiting.

    D (rules.md CA-17 Tripwire): the previous shape asked whether the loop had a `break` reachable
    at its own level and exempted it — that let a daemon that breaks on a stop flag through. A
    `break`/`return` inside no longer exempts anything; only the presence of a wait matters."""

    def __init__(self) -> None:
        self.found = False

    def visit_Await(self, node: ast.Await) -> None:
        self.found = True
        self.generic_visit(node)

    def visit_AsyncFor(self, node: ast.AsyncFor) -> None:
        self.found = True  # iterating an async stream waits on the world
        self.generic_visit(node)

    def visit_AsyncWith(self, node: ast.AsyncWith) -> None:
        self.found = True
        self.generic_visit(node)

    def visit_Call(self, node: ast.Call) -> None:
        if isinstance(node.func, ast.Attribute):
            name = node.func.attr
        elif isinstance(node.func, ast.Name):
            name = node.func.id
        else:
            name = None
        if name in _SLEEP_CALLEE_NAMES:
            self.found = True
        self.generic_visit(node)

    def visit_FunctionDef(self, node: ast.FunctionDef) -> None:
        pass

    def visit_AsyncFunctionDef(self, node: ast.AsyncFunctionDef) -> None:
        pass

    def visit_Lambda(self, node: ast.Lambda) -> None:
        pass


def _is_infinite_form(node: ast.While) -> bool:
    return isinstance(node.test, ast.Constant) and node.test.value is True


def _loop_waits(node: ast.While) -> bool:
    finder = _LoopWaitFinder()
    for stmt in node.body:
        finder.visit(stmt)
    return finder.found


def check_ca_17(ctx: Ctx) -> list[Finding]:
    findings = []
    for path in ctx.py_files():
        if ctx.ring_of_path(path) != "use_cases":
            continue
        lines = path.read_text(encoding="utf-8").splitlines()
        for node in ast.walk(ctx.tree(path)):
            if isinstance(node, ast.While) and _is_infinite_form(node) and _loop_waits(node):
                findings.append(
                    Finding(
                        "CA-17",
                        "triggers-outside-use-cases",
                        ctx.relpath(path),
                        node.lineno,
                        lines[node.lineno - 1].strip(),
                        "move the loop to a <Thing>Timer in interfaces/scheduling/ that calls the "
                        "interactor inward",
                        symbol=path.stem,
                    )
                )
    return findings


# =====================================================================================
# CA-18 queries-outside-code (recommended — only when the project has opted in with a queries dir)
# =====================================================================================


def _looks_like_sql(value: str, pattern: re.Pattern[str]) -> bool:
    """ANCHORED at the start of the stripped string, not a search anywhere in it, AND multi-word.

    A real query constant looks like `\"\"\"SELECT ... FROM ...\"\"\"` — the keyword IS the first
    word, followed by more of the statement. Searching anywhere would also match a long docstring
    that merely happens to contain the common English word "with" or "update" in prose (the old
    chat-v2 tree's module docstrings hit that, always reported at the docstring's own start line).
    Anchoring alone still false-positives on a BARE single-word literal that happens to equal a
    keyword and is not SQL at all — `frozenset({"index", "create", "update", "delete"})`, an
    OpenSearch bulk-action vocabulary, or a stopword set containing the literal string "with" — so
    a match additionally requires more than one word."""
    stripped = value.lstrip()
    return bool(pattern.match(stripped)) and len(stripped.split()) > 1


def _files_that_can_run_sql(ctx: Ctx) -> list[Path]:
    """The hand-written files CA-18 judges: every module of a package (a directory) in which some
    module imports a library that runs SQL text (`Config.sql_driver_imports`) or a module under a
    generated dir (generated queries hand out an executor that takes SQL text). The whole package
    counts because a module calls the methods of a handle built next door without importing the
    handle's library. A `TYPE_CHECKING` import counts: a module that names a connection type can
    be handed one. A statement kept in a package that imports neither and handed to another
    package's method that takes SQL text is not seen."""
    roots = list(ctx.config.sql_driver_imports)
    for generated in ctx.config.generated_dirs:
        roots.append(ctx.config.root_package + "." + generated.strip("/").replace("/", "."))

    def under_a_root(module: str) -> bool:
        return any(module == root or module.startswith(root + ".") for root in roots)

    reaches = {
        path.parent for path in ctx.py_files() if any(under_a_root(e.module) for e in ctx.imports(path))
    }
    return [path for path in ctx.py_files() if path.parent in reaches]


def check_ca_18(ctx: Ctx) -> list[Finding] | None:
    if not ctx.config.queries_dir:
        return None  # not adopted; audit reports this rule n/a, never FAIL
    pattern = re.compile(ctx.config.sql_keyword_pattern, re.IGNORECASE)
    findings = []
    for path in _files_that_can_run_sql(ctx):
        rel = path.relative_to(ctx.src_root).as_posix()
        if rel.startswith(ctx.config.queries_dir.rstrip("/") + "/"):
            continue
        for node in ast.walk(ctx.tree(path)):
            if (
                isinstance(node, ast.Constant)
                and isinstance(node.value, str)
                and _looks_like_sql(node.value, pattern)
            ):
                findings.append(
                    Finding(
                        "CA-18",
                        "queries-outside-code",
                        ctx.relpath(path),
                        node.lineno,
                        "SQL keyword in a string literal",
                        f"move the statement into {ctx.config.queries_dir} and call the generated method",
                        symbol=path.stem,
                    )
                )
    return findings


# =====================================================================================
# CA-21 adapters-take-data-not-policy
# =====================================================================================

_CA21_ALLOWED_USE_CASES_SUBMODULES = ("ports", "dto", "errors", "config")


def check_ca_21(ctx: Ctx) -> list[Finding]:
    """Providers and repositories may import from `use_cases` only its contract modules — never
    an interactor or a policy module (rules.md CA-21). Scans `providers_dir`/`repositories_dir`
    and `mechanism_dirs`, which CA-22 makes the whole of hand-written `infrastructure/`
    (settings module aside)."""
    findings = []
    scoped_prefixes = (
        ctx.config.providers_dir + "/",
        ctx.config.repositories_dir + "/",
        *(d.rstrip("/") + "/" for d in ctx.config.mechanism_dirs),
    )
    use_cases_path = ctx.config.arch_rings["use_cases"]["path"].replace("/", ".")
    use_cases_prefix = ctx.config.root_package + "." + use_cases_path
    allowed_modules = {f"{use_cases_prefix}.{sub}" for sub in _CA21_ALLOWED_USE_CASES_SUBMODULES}

    for path in ctx.py_files():
        rel = path.relative_to(ctx.src_root).as_posix()
        if not rel.startswith(scoped_prefixes):
            continue
        for edge in ctx.imports(path):
            if edge.type_only:
                continue
            if ctx.ring_of_module(edge.module) != "use_cases":
                continue
            if any(edge.module == m or edge.module.startswith(m + ".") for m in allowed_modules):
                continue
            findings.append(
                Finding(
                    "CA-21",
                    "adapters-take-data-not-policy",
                    ctx.relpath(path),
                    edge.lineno,
                    f"adapter imports use_cases module `{edge.module}` directly — only "
                    "ports/dto/errors/config are allowed",
                    "pass the computed inputs as a named record through the port; the interactor "
                    "decides WHAT",
                    symbol=path.stem,
                )
            )
    return findings


# =====================================================================================
# CA-22 infrastructure-holds-only-adapters
# =====================================================================================


def _ca22_allowed_prefixes(ctx: Ctx) -> tuple[set[str], list[str]]:
    """(exact files, directory prefixes) a hand-written file under `infrastructure/` may sit at,
    relative to `src_root`: the ring's own package init, the settings module (file or package),
    `providers_dir/`, `repositories_dir/`, any generated dir (already dropped by `py_files`) and
    any mechanism dir (whose imports `_ca22_mechanism_findings` polices)."""
    infra = ctx.config.arch_rings["infrastructure"]["path"]
    exact = {f"{infra}/__init__.py"}
    prefixes = [ctx.config.providers_dir + "/", ctx.config.repositories_dir + "/"]
    prefixes += [d.rstrip("/") + "/" for d in ctx.config.generated_dirs]
    prefixes += [d + "/" for d in _valid_mechanism_dirs(ctx)]
    settings_rel = _settings_rel(ctx)
    if settings_rel is not None:
        exact.add(settings_rel + ".py")
        prefixes.append(settings_rel + "/")
    return exact, prefixes


def _settings_rel(ctx: Ctx) -> str | None:
    """The settings module as a path relative to `src_root`, without `.py`."""
    root = ctx.config.root_package
    settings = ctx.config.settings_module
    if not settings.startswith(root + "."):
        return None
    return settings[len(root) + 1 :].replace(".", "/")


def _overlaps(a: str, b: str) -> bool:
    return a == b or a.startswith(b + "/") or b.startswith(a + "/")


def _mechanism_dir_problems(ctx: Ctx) -> list[tuple[int, str, str]]:
    """(index, entry, fix) for every `mechanism_dirs` entry that is not strictly under the
    infrastructure ring, overlaps an adapter/generated/settings home, or repeats an earlier one."""
    infra = ctx.config.arch_rings["infrastructure"]["path"].rstrip("/")
    reserved = [ctx.config.providers_dir, ctx.config.repositories_dir, *ctx.config.generated_dirs]
    settings_rel = _settings_rel(ctx)
    if settings_rel is not None:
        reserved.append(settings_rel)
    reserved = [r.rstrip("/") for r in reserved]
    problems, seen = [], set()
    for index, entry in enumerate(d.rstrip("/") for d in ctx.config.mechanism_dirs):
        if entry in seen:
            problems.append((index, entry, "delete the duplicate Config.mechanism_dirs entry"))
            continue
        seen.add(entry)
        outside_infra = not entry.startswith(infra + "/")
        if outside_infra or any(_overlaps(entry, r) for r in reserved):
            fix = f"point the Config.mechanism_dirs entry at its own dir under {infra}/, or delete it"
            problems.append((index, entry, fix))
    return problems


def _valid_mechanism_dirs(ctx: Ctx) -> list[str]:
    """`mechanism_dirs` minus every invalid entry: an invalid one widens nothing."""
    invalid = {index for index, _, _ in _mechanism_dir_problems(ctx)}
    entries = (d.rstrip("/") for d in ctx.config.mechanism_dirs)
    return [entry for index, entry in enumerate(entries) if index not in invalid]


def _ca22_mechanism_config_findings(ctx: Ctx) -> list[Finding]:
    infra = ctx.config.arch_rings["infrastructure"]["path"].rstrip("/")
    return [
        Finding(
            "CA-22",
            "infrastructure-holds-only-adapters",
            f"{ctx.config.src_root}/{entry}",
            0,
            f"mechanism dir `{entry}` must be a sub-dir of {infra}/ disjoint from providers/, "
            "repositories/ and generated dirs",
            fix,
            symbol=entry,
        )
        for _, entry, fix in _mechanism_dir_problems(ctx)
    ]


def _ca22_mechanism_findings(ctx: Ctx) -> list[Finding]:
    """The tripwire that pays for the `mechanism_dirs` widening: a declared dir that matches no
    source file fails (a moved dir must not pass empty), and a file in one may import no
    first-party module outside utils/ or its own dir — no domain, use case, interface, bootstrap,
    provider, repository, generated code, settings, or another mechanism dir — and no third-party
    module outside `thirdparty_allow_everywhere`."""
    findings = []
    root = ctx.config.root_package
    everywhere = {e["module"] for e in ctx.config.thirdparty_allow_everywhere}
    for mech in _valid_mechanism_dirs(ctx):
        own_module = root + "." + mech.replace("/", ".")
        files = [p for p in ctx.py_files() if p.relative_to(ctx.src_root).as_posix().startswith(mech + "/")]
        if not files:
            findings.append(
                Finding(
                    "CA-22",
                    "infrastructure-holds-only-adapters",
                    f"{ctx.config.src_root}/{mech}",
                    0,
                    f"mechanism dir `{mech}` matches no source file",
                    "fix the Config.mechanism_dirs entry if the dir moved, or delete it",
                    symbol=mech,
                )
            )
        for path in files:
            for edge in ctx.imports(path):
                ring = ctx.ring_of_module(edge.module)
                if ring is None:
                    findings += _ca22_mechanism_thirdparty_finding(ctx, path, mech, edge, everywhere)
                    continue
                if ring == "utils":
                    continue
                if edge.module == own_module or edge.module.startswith(own_module + "."):
                    continue
                findings.append(
                    Finding(
                        "CA-22",
                        "infrastructure-holds-only-adapters",
                        ctx.relpath(path),
                        edge.lineno,
                        f"mechanism dir `{mech}` imports `{edge.module}`; a mechanism knows no store, "
                        "entity or port",
                        "move the store/entity/port knowledge into an adapter under repositories/ "
                        "that composes the mechanism",
                        symbol=path.stem,
                    )
                )
    return findings


def _ca22_mechanism_thirdparty_finding(
    ctx: Ctx, path: Path, mech: str, edge: ImportEdge, everywhere: set[str]
) -> list[Finding]:
    top = edge.module.split(".")[0]
    if is_stdlib(top) or top in everywhere:
        return []
    return [
        Finding(
            "CA-22",
            "infrastructure-holds-only-adapters",
            ctx.relpath(path),
            edge.lineno,
            f"mechanism dir `{mech}` imports third-party `{top}`; a mechanism is stdlib-only",
            "move the SDK use into a provider and hand the mechanism a narrow Protocol it owns, "
            "satisfied by the composing repository",
            symbol=path.stem,
        )
    ]


def _ca22_provider_imports_mechanism_findings(ctx: Ctx) -> list[Finding]:
    """Only repositories compose a mechanism: a provider or generated file importing a declared
    mechanism dir fails. Bootstrap may import it to wire it; inner rings and interfaces are
    already barred from infrastructure by CA-01."""
    root = ctx.config.root_package
    mechs = [(m, root + "." + m.replace("/", ".")) for m in _valid_mechanism_dirs(ctx)]
    if not mechs:
        return []
    providers = ctx.config.providers_dir.rstrip("/") + "/"
    scanned = [p for p in ctx.py_files() if p.relative_to(ctx.src_root).as_posix().startswith(providers)]
    for gen in ctx.config.generated_dirs:
        gen_path = ctx.src_root / gen.rstrip("/")
        scanned += sorted(gen_path.rglob("*.py")) if gen_path.is_dir() else []
    findings = []
    for path in scanned:
        for edge in ctx.imports(path):
            for mech, module in mechs:
                if edge.module == module or edge.module.startswith(module + "."):
                    findings.append(
                        Finding(
                            "CA-22",
                            "infrastructure-holds-only-adapters",
                            ctx.relpath(path),
                            edge.lineno,
                            f"provider imports mechanism `{mech}`; only repositories compose a mechanism",
                            "compose the mechanism in a repository under repositories/ and wire it in "
                            "bootstrap; the provider only opens the service",
                            symbol=path.stem,
                        )
                    )
    return findings


def check_ca_22(ctx: Ctx) -> list[Finding]:
    """Every hand-written module under `infrastructure/` lives in providers/, repositories/, a
    generated dir, a mechanism dir, or is the settings module (rules.md CA-22). A loose module
    anywhere else sits outside every import contract that scopes those subdirectories (CA-07,
    CA-08, CA-21)."""
    findings = _ca22_mechanism_config_findings(ctx)
    findings += _ca22_mechanism_findings(ctx)
    findings += _ca22_provider_imports_mechanism_findings(ctx)
    exact, prefixes = _ca22_allowed_prefixes(ctx)
    for path in ctx.py_files():
        if ctx.ring_of_path(path) != "infrastructure":
            continue
        rel = path.relative_to(ctx.src_root).as_posix()
        if rel in exact or any(rel.startswith(p) for p in prefixes):
            continue
        findings.append(
            Finding(
                "CA-22",
                "infrastructure-holds-only-adapters",
                ctx.relpath(path),
                1,
                f"`{rel}` sits outside providers/, repositories/, generated code, declared mechanism "
                "dirs and settings",
                "lifecycle/SDK -> providers/; implements a port over a provider -> repositories/; "
                "triggers a use case -> interfaces/<trigger>/; tech-agnostic machinery shared by "
                "repositories -> a declared mechanism dir (`mechanism_dirs`); an adapter needing "
                "another store's capability -> a narrow Protocol owned by the consumer, satisfied "
                "structurally by the concrete repository, wired in bootstrap — never an import of "
                "it; generated code -> Config.generated_dirs (RP-6)",
                symbol=path.stem,
            )
        )
    return findings


# =====================================================================================
# CA-23 placement-manifest
# =====================================================================================


def glob_regex(glob: str) -> re.Pattern[str]:
    """Placement glob -> anchored regex (use with `fullmatch`). `**/` = zero or more whole
    directories, a trailing/bare `**` = anything, `*` = any run of non-`/` chars, `?` = one
    non-`/` char; everything else literal. Same semantics in every kit."""
    out: list[str] = []
    i = 0
    while i < len(glob):
        if glob.startswith("**/", i):
            out.append("(?:[^/]+/)*")
            i += 3
        elif glob.startswith("**", i):
            out.append(".*")
            i += 2
        elif glob[i] == "*":
            out.append("[^/]*")
            i += 1
        elif glob[i] == "?":
            out.append("[^/]")
            i += 1
        else:
            out.append(re.escape(glob[i]))
            i += 1
    return re.compile("".join(out))


def _public_type_names(tree: ast.Module) -> list[tuple[str, int]]:
    type_alias = getattr(ast, "TypeAlias", None)
    names = []
    for node in tree.body:
        if isinstance(node, ast.ClassDef):
            names.append((node.name, node.lineno))
        elif type_alias is not None and isinstance(node, type_alias):
            names.append((node.name.id, node.lineno))
    return [(n, line) for n, line in names if not n.startswith("_")]


def check_ca_23(ctx: Ctx) -> list[Finding] | None:
    """Closed-world placement manifest (rules.md CA-23): (a) every hand-written file matches a
    row, (b) public top-level type names fullmatch the row's `class_names`, (c) no type anywhere
    ends in a banned suffix, (d) every row still matches a file. None (N/A) when not adopted."""
    placements = ctx.config.placements
    if not placements:
        return None
    compiled = [(p, glob_regex(p["glob"])) for p in placements]
    banned = tuple(ctx.config.banned_type_suffixes)
    matched_globs: set[str] = set()
    findings: list[Finding] = []

    def finding(path: str, line: int, what: str, fix: str, symbol: str) -> Finding:
        return Finding("CA-23", "placement-manifest", path, line, what, fix, symbol=symbol)

    for path in ctx.py_files():
        rel = ctx.relpath(path)
        row = next((p for p, rx in compiled if rx.fullmatch(rel)), None)
        tree = ctx.tree(path)
        if row is None:
            findings.append(
                finding(
                    rel,
                    1,
                    f"`{rel}` matches no placement row",
                    "find its row in ARCHITECTURE.md 'Where does new code go'; none fits -> STOP "
                    "and ask. Never park it at a root or widen a row (RP-7)",
                    path.stem,
                )
            )
        else:
            matched_globs.add(row["glob"])
            pattern = row.get("class_names")
            if pattern is not None:
                for name, line in _public_type_names(tree):
                    if not re.fullmatch(pattern, name):
                        findings.append(
                            finding(
                                rel,
                                line,
                                f"`{name}` does not match /{pattern}/ ({row['role']}, row `{row['glob']}`)",
                                "rename it for its role, or move it to the directory that role lives in",
                                name,
                            )
                        )
        for node in ast.walk(tree):
            if isinstance(node, ast.ClassDef) and banned and node.name.lstrip("_").endswith(banned):
                findings.append(
                    finding(
                        rel,
                        node.lineno,
                        f"`{node.name}` ends in a banned suffix ({', '.join(banned)})",
                        "a loop that fires a use case is a <Thing>Timer/<Thing>Consumer in "
                        "interfaces/<trigger>/; a DB/SDK client is a <Tech>Provider (CA-17)",
                        node.name,
                    )
                )
    for p in placements:
        if p["glob"] not in matched_globs:
            findings.append(
                finding(
                    p["glob"],
                    0,
                    f"placement row `{p['glob']}` ({p['role']}) matches no file",
                    "delete the row, or fix its glob if the files moved (RP-7)",
                    "dead-row",
                )
            )
    return findings


# =====================================================================================
# CA-24 sources-are-tracked (recommended — needs git; N/A outside a git work tree)
# =====================================================================================


def _git_work_tree_binary(repo_root: Path) -> str | None:
    """The git binary when `repo_root` sits inside a git work tree, else None."""
    git = shutil.which("git")
    if git is None:
        return None
    probe = subprocess.run(
        [git, "rev-parse", "--is-inside-work-tree"],
        cwd=repo_root,
        capture_output=True,
        text=True,
        check=False,
    )
    if probe.returncode != 0 or probe.stdout.strip() != "true":
        return None
    return git


def _ca24_tracked_candidates(ctx: Ctx) -> list[str]:
    """Hand-written source files plus the build files that exist, repo-root relative, sorted."""
    paths = [ctx.relpath(p) for p in ctx.py_files()]
    paths += [name for name in ctx.config.build_files if (ctx.repo_root / name).is_file()]
    return sorted(set(paths))


def check_ca_24(ctx: Ctx) -> list[Finding] | None:
    """No hand-written source file or build file matches a .gitignore rule (rules.md CA-24): an
    ignored file imports fine locally but is missing from every clean checkout and image. One
    `git check-ignore --stdin -v` from the repo root; None (N/A) without git or a work tree."""
    git = _git_work_tree_binary(ctx.repo_root)
    if git is None:
        return None
    paths = _ca24_tracked_candidates(ctx)
    if not paths:
        return []
    result = subprocess.run(
        [git, "check-ignore", "--stdin", "-v", "-z"],
        cwd=ctx.repo_root,
        input="".join(path + "\0" for path in paths),
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode == 1:
        return []
    if result.returncode != 0:
        return [
            Finding(
                "CA-24",
                "sources-are-tracked",
                ".gitignore",
                0,
                f"git check-ignore failed (exit {result.returncode}): {result.stderr.strip()}",
                "fix the git error and rerun",
                symbol="git-check-ignore",
            )
        ]
    fields = result.stdout.split("\0")
    findings = []
    for i in range(0, len(fields) - 3, 4):
        source, linenum, pattern, path = fields[i : i + 4]
        if pattern.startswith("!"):
            continue  # `-v` also reports a path a `!pattern` re-includes; it is not ignored
        findings.append(
            Finding(
                "CA-24",
                "sources-are-tracked",
                path,
                0,
                f"`{path}` is ignored by `{source}:{linenum}:{pattern}`",
                "rename the package after what it holds (`build_info`, not `build`) or narrow "
                "the .gitignore pattern",
                symbol=Path(path).stem,
            )
        )
    return findings


# =====================================================================================
# CA-25 named-predicates-over-negated-compounds (recommended; `negated_compound_check`)
# =====================================================================================


def _is_negated_compound(node: ast.AST) -> TypeGuard[ast.UnaryOp]:
    """`not (a and b)` / `not (a or b)`: a `not` whose operand is a whole and/or."""
    return (
        isinstance(node, ast.UnaryOp)
        and isinstance(node.op, ast.Not)
        and isinstance(node.operand, ast.BoolOp)
    )


def check_ca_25(ctx: Ctx) -> list[Finding] | None:
    """No `not (...)` over an and/or in hand-written source (rules.md CA-25). The De Morgan form
    (`not a or not b`) and simple mixes (`n < m and not s`) are not flagged. None (N/A) when
    `Config.negated_compound_check` is off."""
    if not ctx.config.negated_compound_check:
        return None
    findings = []
    for path in ctx.py_files():
        for node in ast.walk(ctx.tree(path)):
            if _is_negated_compound(node):
                findings.append(
                    Finding(
                        "CA-25",
                        "named-predicates-over-negated-compounds",
                        ctx.relpath(path),
                        node.lineno,
                        "`not (...)` over an and/or",
                        "extract a named predicate (`while not self._drained()`); never De Morgan "
                        "it into `not a or not b`",
                        symbol=path.stem,
                    )
                )
    return findings


# =====================================================================================
# CA-26 function-examples (recommended; `function_examples_check`)
# =====================================================================================

_EXAMPLE_HEADERS = frozenset({"Example:", "Examples:"})
_DOCTEST_DIRECTIVE = re.compile(r"\s*#\s*doctest:.*$")
_PROPERTY_DECORATORS = frozenset({"property", "cached_property", "setter", "deleter"})
_CA26_FIX = (
    "add an `Example:` block with `>>>` call (args + kwargs) and its return sample; "
    "`# doctest: +SKIP` when impure"
)

_Def = ast.FunctionDef | ast.AsyncFunctionDef


@dataclass(frozen=True)
class _ExampleStatement:
    """One parsed `>>>` statement of an Example block, and whether an expected-output line follows."""

    tree: ast.Module
    has_output: bool


def _trailing_name(node: ast.expr) -> str:
    """The last name of a callee or decorator: `overload` for `@overload`, `@typing.overload` and
    `@overload(...)`; `setter` for `@x.setter`; `get` for `store.get`."""
    if isinstance(node, ast.Call):
        node = node.func
    if isinstance(node, ast.Attribute):
        return node.attr
    return node.id if isinstance(node, ast.Name) else ""


def _example_scoped_defs(
    node: ast.AST, prefix: str = "", in_class: bool = False
) -> list[tuple[_Def, str, bool]]:
    """(def, qualname, is_method) for every def at module level or directly in a class body
    (classes nest); a def's own body is never entered, so closures are not returned."""
    found: list[tuple[_Def, str, bool]] = []
    for child in ast.iter_child_nodes(node):
        if isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef)):
            found.append((child, prefix + child.name, in_class))
        elif isinstance(child, ast.ClassDef):
            found += _example_scoped_defs(child, f"{prefix}{child.name}.", True)
        elif not isinstance(child, ast.expr):
            found += _example_scoped_defs(child, prefix, in_class)
    return found


def _prompt_body(line: str, prompt: str) -> str | None:
    """The text after a doctest prompt (`>>>` or `...`, one following space dropped), or None."""
    stripped = line.lstrip()
    if not stripped.startswith(prompt):
        return None
    body = stripped[len(prompt) :]
    return body[1:] if body.startswith(" ") else body


def _parse_example_source(source: str) -> ast.Module | None:
    """`ast.parse` of one doctest statement, a bare leading `await ` stripped first; None when it
    does not parse."""
    text = source.strip()
    if text.startswith("await "):
        text = text[len("await ") :]
    try:
        return ast.parse(text)
    except SyntaxError:
        return None


def _example_statements(docstring: str) -> list[_ExampleStatement] | None:
    """The parsed `>>>` statements after the first `Example:`/`Examples:` header line (`...`
    continuation lines joined, `# doctest:` directives stripped); None when there is no header."""
    lines = docstring.splitlines()
    header = next((i for i, line in enumerate(lines) if line.strip() in _EXAMPLE_HEADERS), None)
    if header is None:
        return None
    statements: list[_ExampleStatement] = []
    i = header + 1
    while i < len(lines):
        body = _prompt_body(lines[i], ">>>")
        i += 1
        if body is None:
            continue
        parts = [_DOCTEST_DIRECTIVE.sub("", body)]
        while i < len(lines) and (continuation := _prompt_body(lines[i], "...")) is not None:
            parts.append(_DOCTEST_DIRECTIVE.sub("", continuation))
            i += 1
        has_output = i < len(lines) and bool(lines[i].strip()) and _prompt_body(lines[i], ">>>") is None
        tree = _parse_example_source("\n".join(parts))
        if tree is not None:
            statements.append(_ExampleStatement(tree, has_output))
    return statements


def _uncovered_parameters(fn: _Def, is_method: bool, call: ast.Call) -> list[str]:
    """Parameters without a default that `call` leaves out (self/cls dropped for a non-static
    method): a positional-or-keyword one passed neither by position (a `*starred` arg covers every
    positional slot) nor by keyword; a keyword-only one not passed by keyword; `*args` with no
    positional beyond the declared ones; `**kwargs` with no undeclared keyword (or `**mapping`)."""
    args = fn.args
    positional = [a.arg for a in args.posonlyargs + args.args]
    required = positional[: len(positional) - len(args.defaults)]
    if is_method and positional and not any(_trailing_name(d) == "staticmethod" for d in fn.decorator_list):
        positional, required = positional[1:], required[1:]
    starred = any(isinstance(a, ast.Starred) for a in call.args)
    passed = sum(1 for a in call.args if not isinstance(a, ast.Starred))
    keywords = {k.arg for k in call.keywords if k.arg is not None}
    uncovered = [] if starred else [name for name in required[passed:] if name not in keywords]
    uncovered += [
        a.arg
        for a, default in zip(args.kwonlyargs, args.kw_defaults, strict=True)
        if default is None and a.arg not in keywords
    ]
    if args.vararg and not starred and passed <= len(positional):
        uncovered.append(f"*{args.vararg.arg}")
    undeclared = keywords - set(positional) - {a.arg for a in args.kwonlyargs}
    if args.kwarg and not undeclared and all(k.arg is not None for k in call.keywords):
        uncovered.append(f"**{args.kwarg.arg}")
    return uncovered


def _calls_to(tree: ast.Module, name: str) -> list[ast.Call]:
    """Every call in `tree` whose callee is `name` or `<anything>.name`."""
    return [
        node for node in ast.walk(tree) if isinstance(node, ast.Call) and _trailing_name(node.func) == name
    ]


def _accesses(tree: ast.Module, name: str) -> bool:
    """`tree` touches an attribute `name` (`handler.router`)."""
    return any(isinstance(node, ast.Attribute) and node.attr == name for node in ast.walk(tree))


def _example_problem(fn: _Def, qualname: str, is_method: bool) -> str | None:
    """The first CA-26 failure of one def (no docstring, no Example section, no example call,
    uncovered parameters, no return sample), or None when it complies."""
    docstring = ast.get_docstring(fn)
    if docstring is None:
        return f"{qualname}: no docstring"
    statements = _example_statements(docstring)
    if statements is None:
        return f"{qualname}: no Example section"
    if any(_trailing_name(d) in _PROPERTY_DECORATORS for d in fn.decorator_list):
        covering = [s for s in statements if _accesses(s.tree, fn.name)]
        if not covering:
            return f"{qualname}: no example call"
    else:
        gaps = [
            (s, _uncovered_parameters(fn, is_method, call))
            for s in statements
            for call in _calls_to(s.tree, fn.name)
        ]
        if not gaps:
            return f"{qualname}: no example call"
        covering = [s for s, gap in gaps if not gap]
        if not covering:
            fewest = min((gap for _s, gap in gaps), key=len)
            return f"{qualname}: uncovered parameters: {', '.join(fewest)}"
    returns_none = isinstance(fn.returns, ast.Constant) and fn.returns.value is None
    if not returns_none and not any(s.has_output for s in covering):
        return f"{qualname}: no return sample"
    return None


def check_ca_26(ctx: Ctx) -> list[Finding] | None:
    """Every hand-written module-level function and method (dunders, `@overload` stubs and
    closures exempt) ends its docstring with an `Example:` doctest block: a call covering every
    parameter without a default and the value it returns (rules.md CA-26). None (N/A) when
    `Config.function_examples_check` is off."""
    if not ctx.config.function_examples_check:
        return None
    findings = []
    for path in ctx.py_files():
        for fn, qualname, is_method in _example_scoped_defs(ctx.tree(path)):
            dunder = fn.name.startswith("__") and fn.name.endswith("__")
            if dunder or any(_trailing_name(d) == "overload" for d in fn.decorator_list):
                continue
            problem = _example_problem(fn, qualname, is_method)
            if problem is not None:
                findings.append(
                    Finding(
                        "CA-26",
                        "function-examples",
                        ctx.relpath(path),
                        fn.lineno,
                        problem,
                        _CA26_FIX,
                        symbol=qualname,
                    )
                )
    return findings


# =====================================================================================
# CA-30 no-flag-arguments (recommended; `flag_argument_check`)
# =====================================================================================

_CA30_FIX = "pass what the flag was worked out from, a named value, or split the function in two (CA-30)"
_CA30_EXEMPT_DECORATORS = frozenset({"setter", "overload"})


def _is_bool_name(node: ast.expr) -> bool:
    """The bare name `bool`."""
    return isinstance(node, ast.Name) and node.id == "bool"


def _is_none(node: ast.expr) -> bool:
    """The literal `None`."""
    return isinstance(node, ast.Constant) and node.value is None


def _is_boolean_annotation(node: ast.expr | None) -> bool:
    """`bool`, `bool | None`, `None | bool` or `Optional[bool]` (`typing.Optional[bool]` too)."""
    if node is None:
        return False
    if _is_bool_name(node):
        return True
    if isinstance(node, ast.BinOp) and isinstance(node.op, ast.BitOr):
        sides = (node.left, node.right)
        return any(_is_bool_name(side) for side in sides) and any(_is_none(side) for side in sides)
    if isinstance(node, ast.Subscript):
        return _trailing_name(node.value) == "Optional" and _is_bool_name(node.slice)
    return False


def _is_boolean_literal(node: ast.expr | None) -> bool:
    """The literal `True` or `False`."""
    return isinstance(node, ast.Constant) and isinstance(node.value, bool)


def _boolean_parameters(fn: _Def) -> list[str]:
    """Names of the parameters of `fn` that are boolean, in order: annotated `bool` (optional or
    not) or defaulting to a literal True/False. Positional-only, positional, keyword-only,
    `*args` and `**kwargs` alike."""
    args = fn.args
    positional = args.posonlyargs + args.args
    no_default: list[ast.expr | None] = [None] * (len(positional) - len(args.defaults))
    defaults = dict(zip((a.arg for a in positional), no_default + args.defaults, strict=True))
    defaults |= dict(zip((a.arg for a in args.kwonlyargs), args.kw_defaults, strict=True))
    names = [
        a.arg
        for a in positional + args.kwonlyargs
        if _is_boolean_annotation(a.annotation) or _is_boolean_literal(defaults[a.arg])
    ]
    if args.vararg and _is_boolean_annotation(args.vararg.annotation):
        names.append(f"*{args.vararg.arg}")
    if args.kwarg and _is_boolean_annotation(args.kwarg.annotation):
        names.append(f"**{args.kwarg.arg}")
    return names


def check_ca_30(ctx: Ctx) -> list[Finding] | None:
    """No hand-written function or method takes a boolean parameter (rules.md CA-30): one finding
    per boolean parameter of every def at module level or directly in a class body (Protocol and
    ABC stubs included), at its `def` line. Property setters, `@overload` stubs and closures are
    not flagged. None (N/A) when `Config.flag_argument_check` is off."""
    if not ctx.config.flag_argument_check:
        return None
    findings = []
    for path in ctx.py_files():
        for fn, qualname, _is_method in _example_scoped_defs(ctx.tree(path)):
            if any(_trailing_name(d) in _CA30_EXEMPT_DECORATORS for d in fn.decorator_list):
                continue
            for parameter in _boolean_parameters(fn):
                findings.append(
                    Finding(
                        "CA-30",
                        "no-flag-arguments",
                        ctx.relpath(path),
                        fn.lineno,
                        f"`{qualname}` takes the boolean parameter `{parameter}`",
                        _CA30_FIX,
                        symbol=qualname,
                    )
                )
    return findings


# =====================================================================================
# RP-1: ring registry meta-checks
# =====================================================================================


def check_rp1_ring_registry(ctx: Ctx) -> list[Finding]:
    findings = []
    registered = {cfg["path"].split("/")[0] for cfg in ctx.config.arch_rings.values()}
    generated_tops = {d.split("/")[0] for d in ctx.config.generated_dirs}
    if ctx.src_root.is_dir():
        for entry in sorted(ctx.src_root.iterdir()):
            if not entry.is_dir() or entry.name == "__pycache__":
                continue
            if entry.name in registered or entry.name in generated_tops:
                continue
            findings.append(
                Finding(
                    "RP-1",
                    "ring-registry",
                    ctx.relpath(entry),
                    0,
                    f"unknown package '{entry.name}' under {ctx.config.src_root}",
                    "register it as a ring in arch_checks.py's Config.arch_rings, or add it to "
                    "generated_dirs (RP-1)",
                    symbol=entry.name,
                )
            )
    for ring_name, cfg in ctx.config.arch_rings.items():
        ring_dir = ctx.src_root / cfg["path"]
        matched = list(ring_dir.rglob("*.py")) if ring_dir.is_dir() else []
        if not matched:
            findings.append(
                Finding(
                    "RP-1",
                    "ring-registry",
                    ctx.relpath(ring_dir),
                    0,
                    f"ring '{ring_name}' matched no files",
                    "a moved or renamed ring must not pass empty — update Config.arch_rings (RP-1)",
                    symbol=ring_name,
                )
            )
    return findings


def check_rp5_wiring_module(ctx: Ctx) -> list[Finding]:
    wiring_path = ctx.repo_root / ctx.config.wiring_module
    if wiring_path.is_file():
        return []
    return [
        Finding(
            "RP-5",
            "wiring-module",
            ctx.config.wiring_module,
            0,
            f"wiring module not found at {ctx.config.wiring_module}",
            "update Config.wiring_module (RP-5)",
            symbol="wiring_module",
        )
    ]


# =====================================================================================
# Rule registry — the §Checks table `lang/python.md` documents.
# =====================================================================================

MECHANICAL_CHECKS = {
    "CA-01": check_ca_01,
    "CA-02": check_ca_02,
    "CA-03": check_ca_03,
    "CA-04": check_ca_04,
    "CA-05": check_ca_05,
    "CA-06": check_ca_06,
    "CA-07": check_ca_07,
    "CA-08": check_ca_08,
    "CA-09": check_ca_09,
    "CA-10": check_ca_10,
    "CA-11": check_ca_11,
    "CA-12": check_ca_12,
    "CA-13": check_ca_13,
    "CA-14": check_ca_14,
    "CA-15": check_ca_15,
    "CA-16": check_ca_16,
    "CA-17": check_ca_17,
    "CA-18": check_ca_18,  # returns None (n/a) when not adopted
    "CA-21": check_ca_21,
    "CA-22": check_ca_22,
    "CA-23": check_ca_23,  # returns None (n/a) when Config.placements is empty
    "CA-24": check_ca_24,  # returns None (n/a) without git or outside a git work tree
    "CA-25": check_ca_25,  # returns None (n/a) when Config.negated_compound_check is off
    "CA-26": check_ca_26,  # returns None (n/a) when Config.function_examples_check is off
    "CA-30": check_ca_30,  # returns None (n/a) when Config.flag_argument_check is off
}

SEVERITY = {
    "CA-01": "S1",
    "CA-02": "S3",
    "CA-03": "S3",
    "CA-04": "S1",
    "CA-05": "S3",
    "CA-06": "S3",
    "CA-07": "S1",
    "CA-08": "S2",
    "CA-09": "S1",
    "CA-10": "S2",
    "CA-11": "S2",
    "CA-12": "S2",
    "CA-13": "S2",
    "CA-14": "S2",
    "CA-15": "S1",
    "CA-16": "S1",
    "CA-17": "S3",
    "CA-18": "S4",
    "CA-19": "S4",
    "CA-20": "S3",  # review-only (rules.md); no mechanical check, kept here for report ranking
    "CA-21": "S1",
    "CA-22": "S1",
    "CA-23": "S3",
    "CA-24": "S4",
    "CA-25": "S4",
    "CA-26": "S4",
    "CA-27": "S2",  # review-only (rules.md); no mechanical check, kept here for report ranking
    "CA-28": "S2",  # review-only (rules.md); no mechanical check, kept here for report ranking
    "CA-30": "S4",
    "RP-1": "S1",
    "RP-3": "S1",
    "RP-4": "S1",
    "RP-5": "S1",
}

# =====================================================================================
# Unlayered mode — no ring directories at all: run a smell scan instead (SKILL.md §audit,
# `references/refactor-playbook.md` step 1).
# =====================================================================================


def _has_any_ring(ctx: Ctx) -> bool:
    """Layered only when >=2 ring top dirs are present, or exactly 1 is present AND the wiring
    module already exists on disk. A lone `app/utils/` (plus unrelated dirs) must NOT count as
    layered — that produced spurious RP-1 findings on vibe-coded repos. Mirrors the TS kit's
    `hasAnyRing` (`templates/typescript/tests/architecture/arch-checks.ts`)."""
    if not ctx.src_root.is_dir():
        return False
    tops = {p.name for p in ctx.src_root.iterdir() if p.is_dir()}
    ring_tops = {cfg["path"].split("/")[0] for cfg in ctx.config.arch_rings.values()}
    matched = tops & ring_tops
    if len(matched) >= 2:
        return True
    if len(matched) == 1 and (ctx.repo_root / ctx.config.wiring_module).is_file():
        return True
    return False


_IO_HINTS = re.compile(
    r"\b(open\(|requests\.|httpx\.|socket\.|urlopen|\.execute\(|\.cursor\(|\.connect\(|"
    r"session\.|client\.|os\.environ|os\.getenv)\b"
)
_GETATTR3 = None  # reuses check_ca_12's shape, generic scan below


def _smell_scan(ctx: Ctx) -> list[Finding]:
    findings: list[Finding] = []

    # service locator (CA-09 shape)
    findings += [replace(f, rule_id="CA-09") for f in check_ca_09(ctx)]

    # import guards (CA-10 shape)
    findings += [replace(f, rule_id="CA-10") for f in check_ca_10(ctx)]

    # getattr(x, "literal", default) anywhere (CA-12 shape, unscoped)
    for path in ctx.py_files():
        for node in ast.walk(ctx.tree(path)):
            if not _is_getattr_with_default(node):
                continue
            name_arg = node.args[1]
            if isinstance(name_arg, ast.Constant) and isinstance(name_arg.value, str):
                findings.append(
                    Finding(
                        "CA-12",
                        "read-ports-directly",
                        ctx.relpath(path),
                        node.lineno,
                        f"getattr(..., {name_arg.value!r}, ...)",
                        "name the member on the interface you own and read it directly",
                        symbol=path.stem,
                    )
                )

    # SQL string literals anywhere (CA-18 shape, unscoped)
    sql_pattern = re.compile(ctx.config.sql_keyword_pattern, re.IGNORECASE)
    for path in ctx.py_files():
        for node in ast.walk(ctx.tree(path)):
            if (
                isinstance(node, ast.Constant)
                and isinstance(node.value, str)
                and _looks_like_sql(node.value, sql_pattern)
            ):
                findings.append(
                    Finding(
                        "CA-18",
                        "queries-outside-code",
                        ctx.relpath(path),
                        node.lineno,
                        "SQL keyword in a string literal",
                        "move to a named query file, generate typed code",
                        symbol=path.stem,
                    )
                )

    # while True outside an obvious entry point (CA-17 shape, unscoped)
    for path in ctx.py_files():
        if path.name in ("main.py", "__main__.py"):
            continue
        lines = path.read_text(encoding="utf-8").splitlines()
        for node in ast.walk(ctx.tree(path)):
            if isinstance(node, ast.While) and _is_infinite_form(node) and _loop_waits(node):
                findings.append(
                    Finding(
                        "CA-17",
                        "triggers-outside-use-cases",
                        ctx.relpath(path),
                        node.lineno,
                        lines[node.lineno - 1].strip(),
                        "put the loop in a <Thing>Timer trigger class that calls the logic inward",
                        symbol=path.stem,
                    )
                )

    # module-level functions that look like they do I/O (CA-06 shape, unscoped, heuristic)
    for path in ctx.py_files():
        source = path.read_text(encoding="utf-8")
        for node in ctx.tree(path).body:
            if not isinstance(node, ast.FunctionDef | ast.AsyncFunctionDef):
                continue
            body_src = ast.get_source_segment(source, node) or ""
            if _IO_HINTS.search(body_src):
                findings.append(
                    Finding(
                        "CA-06",
                        "no-free-functions",
                        ctx.relpath(path),
                        node.lineno,
                        f"module-level function `{node.name}` appears to do I/O",
                        "fold into a class as a method; the class's constructor takes its collaborators",
                        symbol=node.name,
                    )
                )

    # constructors instantiating collaborators (CA-05 shape, heuristic)
    for path in ctx.py_files():
        for cls in ast.walk(ctx.tree(path)):
            if not isinstance(cls, ast.ClassDef):
                continue
            for member in cls.body:
                if not isinstance(member, ast.FunctionDef) or member.name != "__init__":
                    continue
                for call in ast.walk(member):
                    if not isinstance(call, ast.Call) or not isinstance(call.func, ast.Name):
                        continue
                    fname = call.func.id
                    if fname[:1].isupper() and fname not in {"TypeError", "ValueError", "RuntimeError"}:
                        findings.append(
                            Finding(
                                "CA-05",
                                "constructor-injection",
                                ctx.relpath(path),
                                call.lineno,
                                f"{cls.name}.__init__ constructs {fname}(...) itself",
                                "take it as a constructor parameter; build it at the composition root",
                                symbol=f"{cls.name}.__init__",
                            )
                        )

    # os.environ / os.getenv reads scattered outside a single config module (CA-08 shape).
    # AST, not a line grep: a grep also matches the words inside a comment or docstring that
    # merely DESCRIBES an env read a line below it, which is a real false positive this fixture
    # class of bug produces (see the old chat-v2 tree's app/config.py:99, a docstring).
    for path in ctx.py_files():
        for node in ast.walk(ctx.tree(path)):
            hit = (
                isinstance(node, ast.Attribute)
                and node.attr == "environ"
                and isinstance(node.value, ast.Name)
                and node.value.id == "os"
            ) or (
                isinstance(node, ast.Call)
                and isinstance(node.func, ast.Attribute)
                and node.func.attr == "getenv"
                and isinstance(node.func.value, ast.Name)
                and node.func.value.id == "os"
            )
            if hit:
                findings.append(
                    Finding(
                        "CA-08",
                        "config-as-values",
                        ctx.relpath(path),
                        node.lineno,
                        ast.unparse(node),
                        "consolidate env reads into one settings module read at the entry point",
                        symbol=path.stem,
                    )
                )

    return dedupe_findings(findings)


# =====================================================================================
# Orchestration: RP-3 exceptions, RP-4 baseline ratchet, report, CLI
# =====================================================================================


def dedupe_findings(findings: list[Finding]) -> list[Finding]:
    """Collapse findings that are the same (rule_id, path, line, what) — e.g. CA-09's
    service-locator scan matching two patterns on one line (`request.app.state.pool` matches
    both `\\brequest\\.app\\b` and `\\bapp\\.state\\b`) reported the same line twice. Order-
    preserving: keeps the first occurrence."""
    seen: set[tuple[str, str, int, str]] = set()
    out: list[Finding] = []
    for f in findings:
        key = (f.rule_id, f.path, f.line, f.what)
        if key in seen:
            continue
        seen.add(key)
        out.append(f)
    return out


def _exception_matches(finding: Finding, exc: dict) -> bool:
    return exc.get("rule") == finding.rule_id and exc.get("path", "") in finding.key


def apply_exceptions(findings: list[Finding], exceptions: list[dict]) -> tuple[list[Finding], list[Finding]]:
    """Returns (kept, stale_exception_findings). A matched finding is dropped from `kept` (it is
    a tolerated exception, not a FAIL); an exception matching nothing is reported as RP-3."""
    kept: list[Finding] = []
    matched_idx: set[int] = set()
    for f in findings:
        hit = False
        for i, exc in enumerate(exceptions):
            if _exception_matches(f, exc):
                matched_idx.add(i)
                hit = True
                break
        if not hit:
            kept.append(f)
    stale = [
        Finding(
            "RP-3",
            "exception-hygiene",
            exc.get("path", ""),
            0,
            f"exception {exc.get('rule')} {exc.get('path')} matches nothing",
            "delete this exception (RP-3)",
            symbol=exc.get("path", ""),
        )
        for i, exc in enumerate(exceptions)
        if i not in matched_idx
    ]
    return kept, stale


def apply_baseline(findings: list[Finding], baseline_path: Path) -> tuple[list[Finding], list[Finding]]:
    """Returns (new_violations_to_report, resolved_baseline_findings). Baseline-listed findings
    that still occur are SUPPRESSED from the report (ratchet: not new, not our problem today) but
    are not returned in either list — callers that want them can inspect `findings` directly."""
    if not baseline_path.exists():
        return findings, []
    entries = {
        line.strip()
        for line in baseline_path.read_text(encoding="utf-8").splitlines()
        if line.strip() and not line.strip().startswith("#")
    }
    current_keys = {f.key for f in findings}
    new_violations = [f for f in findings if f.key not in entries]
    resolved = sorted(entries - current_keys)
    resolved_findings = [
        Finding(
            "RP-4",
            "baseline-ratchet",
            key.split(" ", 1)[-1].split(":")[0] if " " in key else key,
            0,
            f"baseline entry resolved: {key}",
            "remove it from the baseline file (RP-4)",
            symbol=key,
        )
        for key in resolved
    ]
    return new_violations, resolved_findings


def run_mechanical_checks(ctx: Ctx) -> dict[str, list[Finding] | None]:
    return {rule_id: fn(ctx) for rule_id, fn in MECHANICAL_CHECKS.items()}


NA_REASONS = {
    "CA-24": "git unavailable or the root is not inside a git work tree",
    "CA-25": "switched off (Config.negated_compound_check is false)",
    "CA-26": "switched off (Config.function_examples_check is false)",
    "CA-30": "switched off (Config.flag_argument_check is false)",
}


def format_report(findings: list[Finding], na_rules: list[str]) -> str:
    lines = []
    order = {"S1": 0, "S2": 1, "S3": 2, "S4": 3}
    findings_sorted = sorted(
        findings, key=lambda f: (order.get(SEVERITY.get(f.rule_id, "S4"), 4), f.rule_id, f.path, f.line)
    )
    for f in findings_sorted:
        lines.append(f"FAIL  {f.rule_id} {f.name}  {f.path}:{f.line}")
        lines.append(f"      what: {f.what}")
        lines.append(f"      fix:  {f.fix}")
    for rule_id in na_rules:
        lines.append(f"N/A   {rule_id}  {NA_REASONS.get(rule_id, 'not adopted by this project')}")
    return "\n".join(lines)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", required=True, type=Path)
    parser.add_argument("--config", type=Path, default=None)
    parser.add_argument("--format", choices=["text", "json"], default="text")
    parser.add_argument("--write-baseline", action="store_true")
    args = parser.parse_args(argv)

    repo_root = args.root.resolve()
    config = project_config() if repo_root == OWN_PROJECT_ROOT else Config()
    if args.config:
        overrides = json.loads(args.config.read_text(encoding="utf-8"))
        for key, value in overrides.items():
            setattr(config, key, value)

    ctx = Ctx(repo_root, config)

    if not _has_any_ring(ctx):
        findings = _smell_scan(ctx)
        header = "unlayered: smell scan; see references/refactor-playbook.md step 1"
        if args.format == "json":
            print(json.dumps({"header": header, "findings": [f.__dict__ for f in findings]}, indent=2))
        else:
            print(header)
            print(format_report(findings, []))
        return 1 if findings else 0

    by_rule = run_mechanical_checks(ctx)
    na_rules = [rid for rid, findings in by_rule.items() if findings is None]
    all_findings: list[Finding] = [f for findings in by_rule.values() if findings for f in findings]
    all_findings += check_rp1_ring_registry(ctx)
    all_findings += check_rp5_wiring_module(ctx)
    all_findings = dedupe_findings(all_findings)

    kept, stale_exceptions = apply_exceptions(all_findings, config.arch_exceptions)

    baseline_path = repo_root / config.baseline_file
    if args.write_baseline:
        baseline_path.write_text("\n".join(sorted(f.key for f in kept)) + "\n", encoding="utf-8")
        print(f"wrote {len(kept)} entries to {baseline_path}")
        return 0

    new_violations, resolved = apply_baseline(kept, baseline_path)
    report_findings = new_violations + stale_exceptions + resolved

    if args.format == "json":
        print(json.dumps([f.__dict__ for f in report_findings], indent=2))
    else:
        print(format_report(report_findings, na_rules))

    return 1 if report_findings else 0


if __name__ == "__main__":
    raise SystemExit(main())
