/**
 * Self-test for `templates/typescript/tests/architecture/arch-checks.ts`.
 *
 * Not copied into projects — this is the skill's OWN test suite proving the checks tool is
 * correct before it ever reaches a project. Mirrors `selftest/python/test_selftest.py`.
 *
 * One tiny fixture per mechanical rule + per meta-check lives in `fixtures/<name>/src/...`. Each
 * fixture is the shared boilerplate (every ring populated with an inert file, so RP-1's "ring
 * matched no files" and RP-5's "wiring module missing" never fire as NOISE) plus exactly one
 * injected violation — so asserting the exact rule-id set a fixture produces is a real isolation
 * proof, not a coincidence of what else happened to be in the tree.
 *
 * `fixtures/clean_ok/` and the template itself (`templates/typescript/`) are the negative
 * control: zero findings.
 */
import { spawnSync } from "node:child_process";
import * as fs from "node:fs";
import * as os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  applyBaseline,
  applyExceptions,
  checkRp1RingRegistry,
  checkRp5WiringModule,
  createCtx,
  defaultConfig,
  globToRegExp,
  hasAnyRing,
  loadTypeScript,
  MECHANICAL_CHECKS,
  projectConfig,
  SEVERITY,
  smellScan,
  type Config,
  type Finding,
  type Placement,
} from "../../templates/typescript/tests/architecture/arch-checks.ts";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const SKILL_ROOT = path.resolve(HERE, "..", "..");
const ARCH_DIR = path.join(SKILL_ROOT, "templates", "typescript", "tests", "architecture");
const ARCH_CHECKS_PATH = path.join(ARCH_DIR, "arch-checks.ts");
const FIXTURES = path.join(HERE, "fixtures");

const TS_MODULE = await loadTypeScript(HERE);

function runAll(root: string, config: Config = defaultConfig()): Finding[] {
  const ctx = createCtx(TS_MODULE, root, config);
  let findings: Finding[] = [];
  for (const fn of Object.values(MECHANICAL_CHECKS)) {
    const result = fn(ctx);
    if (result) findings = findings.concat(result);
  }
  findings = findings.concat(checkRp1RingRegistry(ctx));
  findings = findings.concat(checkRp5WiringModule(ctx));
  const { kept, stale } = applyExceptions(findings, config.archExceptions);
  const { newViolations, resolved } = applyBaseline(kept, path.join(root, config.baselineFile));
  return [...newViolations, ...stale, ...resolved];
}

function ruleIds(findings: Finding[]): Set<string> {
  return new Set(findings.map((f) => f.ruleId));
}

// ---- one fixture per mechanical rule: exactly that rule id, nothing else ----

const MECHANICAL_FIXTURES: Record<string, string> = {
  ca01_dependency_rule: "CA-01",
  ca03_utils_bottom: "CA-03",
  ca05_no_constructor: "CA-05",
  ca06_free_function: "CA-06",
  // A violation two levels deep under a feature folder (use-cases/greetings/) proves ring
  // classification reads only the FIRST path segment under srcRoot, not a root-only glob.
  ca06_nested_use_case_folder: "CA-06",
  ca09_service_locator: "CA-09",
  ca10_import_guard: "CA-10",
  ca11_tuple_port: "CA-11",
  ca12_getattr_fallback: "CA-12",
  ca12_in_operator_ternary: "CA-12",
  ca13_nullable_collaborator: "CA-13",
  ca15_wiring_await: "CA-15",
  // A feature factory under bootstrap/factories/ is wiring split out of the builder: same ban.
  ca15_factory_await: "CA-15",
  ca16_handler_imports_port: "CA-16",
  ca17_while_true: "CA-17",
  // D correction: a break on a stop flag no longer exempts a loop whose body waits.
  ca17_break_on_stop_flag: "CA-17",
  ca21_adapter_imports_policy: "CA-21",
  // The same import one level deeper: a policy under `use-cases/<feature>/policies/`.
  ca21_adapter_imports_nested_policy: "CA-21",
  // A loose module at the infrastructure root (not providers/, repositories/, generated, settings).
  ca22_loose_infrastructure_module: "CA-22",
};

describe("one fixture per mechanical rule yields exactly its rule id", () => {
  for (const [fixtureName, expectedRule] of Object.entries(MECHANICAL_FIXTURES).sort()) {
    it(fixtureName, () => {
      const found = runAll(path.join(FIXTURES, fixtureName));
      expect(
        ruleIds(found),
        `expected only ${expectedRule}, got ${JSON.stringify(found.map((f) => [f.ruleId, f.path, f.line]))}`,
      ).toEqual(new Set([expectedRule]));
    });
  }
});

it("CA-17 reports under the triggers-outside-use-cases slug, pointing at interfaces/scheduling/", () => {
  const found = runAll(path.join(FIXTURES, "ca17_while_true"));
  expect(found.length).toBeGreaterThan(0);
  for (const f of found) {
    expect(f.name).toBe("triggers-outside-use-cases");
    expect(f.fix).toContain("interfaces/scheduling/");
  }
});

it("CA-22 flags the loose infrastructure-root module and nothing else in the ring", () => {
  const found = runAll(path.join(FIXTURES, "ca22_loose_infrastructure_module"));
  expect(found.map((f) => [f.name, f.path])).toEqual([
    ["infrastructure-holds-only-adapters", "src/infrastructure/retrieval-log-writer.ts"],
  ]);
});

// ---- CA-22 mechanism dirs: the widening and its own tripwire ----

const MECHANISM_BUFFER = `import { okHelper } from "../../utils/ok";

export interface BatchSink<T> {
  writeBatch(items: readonly T[]): Promise<void>;
}

export class WriteBehindBuffer<T> {
  private readonly queue: T[] = [];
  constructor(
    private readonly sink: BatchSink<T>,
    private readonly capacity: number,
  ) {
    this.capacity = okHelper(capacity);
  }
}
`;

function mechanismRepo(extraImport = ""): string {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ca22-mechanism-"));
  fs.cpSync(path.join(FIXTURES, "clean_ok"), root, { recursive: true });
  const mech = path.join(root, "src", "infrastructure", "write-behind");
  fs.mkdirSync(mech);
  fs.writeFileSync(path.join(mech, "write-behind-buffer.ts"), extraImport + MECHANISM_BUFFER);
  return root;
}

const mechanismConfig = (): Config => ({ ...defaultConfig(), mechanismDirs: ["infrastructure/write-behind"] });

describe("CA-22 mechanism dirs", () => {
  it("a declared mechanism dir with a dependency-free file passes", () => {
    expect(runAll(mechanismRepo(), mechanismConfig())).toEqual([]);
  });

  it("the same file undeclared is a loose module", () => {
    expect(runAll(mechanismRepo()).map((f) => [f.ruleId, f.path])).toEqual([
      ["CA-22", "src/infrastructure/write-behind/write-behind-buffer.ts"],
    ]);
  });

  for (const spec of ["../../domain/ok", "../repositories/ok-repository"]) {
    it(`a declared mechanism importing ${spec} fails with the mechanism what`, () => {
      const found = runAll(mechanismRepo(`import type * as leak from "${spec}";\n`), mechanismConfig());
      expect(found.map((f) => [f.ruleId, f.line, f.what])).toEqual([
        [
          "CA-22",
          1,
          `mechanism dir \`infrastructure/write-behind\` imports \`${spec}\`; a mechanism knows no store, entity or port`,
        ],
      ]);
    });
  }

  it("a declared mechanism dir that matches no file fails loudly", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "ca22-mechanism-missing-"));
    fs.cpSync(path.join(FIXTURES, "clean_ok"), root, { recursive: true });
    expect(runAll(root, mechanismConfig()).map((f) => [f.ruleId, f.what])).toEqual([
      ["CA-22", "mechanism dir `infrastructure/write-behind` matches no source file"],
    ]);
  });

  it("a declared mechanism importing a third-party package fails", () => {
    const found = runAll(mechanismRepo(`import { Pool } from "pg";\n`), mechanismConfig());
    expect(found.map((f) => [f.ruleId, f.line, f.what])).toEqual([
      ["CA-22", 1, "mechanism dir `infrastructure/write-behind` imports third-party `pg`; a mechanism is stdlib-only"],
    ]);
  });

  for (const spec of ["zod", "node:events"]) {
    it(`a declared mechanism importing ${spec} (everywhere-allowed / builtin) passes`, () => {
      expect(runAll(mechanismRepo(`import * as dep from "${spec}";\n`), mechanismConfig())).toEqual([]);
    });
  }

  const INVALID_ENTRY = (dir: string): string =>
    `mechanism dir \`${dir}\` must be a sub-dir of infrastructure/ disjoint from providers/, repositories/ and generated dirs`;
  const LOOSE = "loose module in infrastructure/ outside infrastructure/providers/ and infrastructure/repositories/";
  const invalidEntries: Array<[string, string[], Array<[number, string]>]> = [
    // `["infrastructure"]` must not switch the loose-module check off.
    ["the infrastructure ring itself", ["infrastructure"], [[0, INVALID_ENTRY("infrastructure")], [0, LOOSE]]],
    ["a dir outside infrastructure/", ["utils"], [[0, INVALID_ENTRY("utils")], [0, LOOSE]]],
    [
      "a dir inside providers/",
      ["infrastructure/providers/x"],
      [[0, INVALID_ENTRY("infrastructure/providers/x")], [0, LOOSE]],
    ],
    [
      "a duplicate entry",
      ["infrastructure/write-behind", "infrastructure/write-behind"],
      [[0, INVALID_ENTRY("infrastructure/write-behind")]],
    ],
  ];
  for (const [label, dirs, expected] of invalidEntries) {
    it(`a mechanismDirs entry that is ${label} is a config finding`, () => {
      const found = runAll(mechanismRepo(), { ...defaultConfig(), mechanismDirs: dirs });
      expect(found.map((f) => [f.ruleId, f.line, f.what])).toEqual(expected.map(([line, what]) => ["CA-22", line, what]));
    });
  }

  const IMPORTS_MECHANISM = `import { WriteBehindBuffer } from "../write-behind/write-behind-buffer";\n\nexport const buffer = WriteBehindBuffer;\n`;

  it("a provider importing a mechanism fails; only repositories compose one", () => {
    const root = mechanismRepo();
    fs.writeFileSync(path.join(root, "src", "infrastructure", "providers", "pool.ts"), IMPORTS_MECHANISM);
    const found = runAll(root, mechanismConfig());
    expect(found.map((f) => [f.ruleId, f.path, f.line, f.what])).toEqual([
      [
        "CA-22",
        "src/infrastructure/providers/pool.ts",
        1,
        "provider imports mechanism `infrastructure/write-behind`; only repositories compose a mechanism",
      ],
    ]);
  });

  it("a repository importing a mechanism passes", () => {
    const root = mechanismRepo();
    fs.writeFileSync(path.join(root, "src", "infrastructure", "repositories", "buffered.ts"), IMPORTS_MECHANISM);
    expect(runAll(root, mechanismConfig())).toEqual([]);
  });
});

// ---- import-edge collection ----

function cleanRepoWith(relFile: string, text: string): string {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "import-edges-"));
  fs.cpSync(path.join(FIXTURES, "clean_ok"), root, { recursive: true });
  fs.writeFileSync(path.join(root, "src", relFile), text);
  return root;
}

describe("import-edge collection", () => {
  it("`import type {X}` from a forbidden ring is not a CA-01 edge", () => {
    const root = cleanRepoWith("domain/typed.ts", `import type { OkAdapter } from "../infrastructure/providers/ok";\n\nexport type A = OkAdapter;\n`);
    expect(runAll(root)).toEqual([]);
  });

  it("`import x = require(...)` of an outer ring is a CA-01 edge", () => {
    const root = cleanRepoWith("use-cases/required.ts", `import ok = require("../infrastructure/providers/ok");\n\nexport type A = ok.OkAdapter;\n`);
    // CA-04 (use-cases → infrastructure) co-fires on the same edge by design.
    expect(runAll(root).map((f) => [f.ruleId, f.path, f.line])).toEqual([
      ["CA-01", "src/use-cases/required.ts", 1],
      ["CA-04", "src/use-cases/required.ts", 1],
    ]);
  });

  it("`import type x = require(...)` is type-only", () => {
    const root = cleanRepoWith("use-cases/required.ts", `import type ok = require("../infrastructure/providers/ok");\n\nexport type A = ok.OkAdapter;\n`);
    expect(runAll(root)).toEqual([]);
  });
});

// ---- CA-02 counts type-only imports: a driver type in a port is a coupling with no runtime edge ----

describe("CA-02 type-only third-party imports", () => {
  it("a port taking a driver's transaction session through `import type` fails (CA-27)", () => {
    const root = cleanRepoWith(
      "use-cases/ports/progress-port.ts",
      `import type { ClientSession } from "mongoose";\n\nexport interface ProgressPort {\n  save(session: ClientSession): Promise<void>;\n}\n`,
    );
    expect(runAll(root).map((f) => [f.ruleId, f.path, f.line, f.what])).toEqual([
      ["CA-02", "src/use-cases/ports/progress-port.ts", 1, "use-cases imports third-party `mongoose`"],
    ]);
  });

  it("`export type ... from` a driver in domain fails too", () => {
    const root = cleanRepoWith("domain/reexport.ts", `export type { ObjectId } from "mongodb";\n`);
    expect(runAll(root).map((f) => [f.ruleId, f.line])).toEqual([["CA-02", 1]]);
  });

  it("a type-only import of an everywhere-allowed library passes", () => {
    const root = cleanRepoWith("use-cases/typed.ts", `import type { ZodType } from "zod";\n\nexport type Schema = ZodType;\n`);
    expect(runAll(root)).toEqual([]);
  });
});

it("the clean fixture yields nothing", () => {
  expect(runAll(path.join(FIXTURES, "clean_ok"))).toEqual([]);
});

it("the template itself yields nothing", () => {
  const templateRoot = path.join(SKILL_ROOT, "templates", "typescript");
  const findings = runAll(templateRoot, projectConfig());
  expect(findings, JSON.stringify(findings.map((f) => [f.ruleId, f.path, f.line, f.what]))).toEqual([]);
});

// ---- meta-checks ----

describe("meta-checks", () => {
  it("RP-1 unknown top-level package", () => {
    const found = runAll(path.join(FIXTURES, "rp1_unknown_package"));
    expect(ruleIds(found)).toEqual(new Set(["RP-1"]));
    expect(found.some((f) => f.what.includes("rogue"))).toBe(true);
  });

  it("RP-1 empty ring", () => {
    const found = runAll(path.join(FIXTURES, "rp1_empty_ring"));
    expect(ruleIds(found)).toEqual(new Set(["RP-1"]));
    expect(found.some((f) => f.what.includes("matched no files"))).toBe(true);
  });

  it("RP-3 stale exception", () => {
    const config: Config = {
      ...defaultConfig(),
      archExceptions: [
        { rule: "CA-05", path: "src/domain/nonexistent.ts", reason: "made up", owner: "nobody" },
      ],
    };
    const found = runAll(path.join(FIXTURES, "rp3_stale_exception"), config);
    expect(ruleIds(found)).toEqual(new Set(["RP-3"]));
  });

  it("RP-4 a resolved baseline entry must be removed", () => {
    const found = runAll(path.join(FIXTURES, "rp4_baseline"));
    expect(ruleIds(found)).toEqual(new Set(["RP-4"]));
    expect(found.some((f) => f.what.includes("resolved"))).toBe(true);
  });

  it("RP-4 suppresses a still-present violation (the other half of the ratchet)", () => {
    const config = defaultConfig();
    const root = path.join(FIXTURES, "ca05_no_constructor");
    const ctx = createCtx(TS_MODULE, root, config);
    const findings = MECHANICAL_CHECKS["CA-05"]?.(ctx) ?? [];
    expect(findings.length, "fixture must actually contain a CA-05 violation").toBeGreaterThan(0);
    const baselinePath = path.join(root, config.baselineFile);
    const key = findings[0] ? `${findings[0].ruleId} ${findings[0].path}:${findings[0].symbol}` : "";
    fs.writeFileSync(baselinePath, `${key}\n`, "utf8");
    try {
      const { newViolations, resolved } = applyBaseline(findings, baselinePath);
      expect(newViolations).toEqual([]);
      expect(resolved).toEqual([]);
    } finally {
      fs.unlinkSync(baselinePath);
    }
  });

  it("RP-5 missing wiring module", () => {
    const found = runAll(path.join(FIXTURES, "rp5_missing_wiring"));
    expect(ruleIds(found)).toEqual(new Set(["RP-5"]));
  });
});

// ---- unlayered mode ----

describe("unlayered mode", () => {
  it("the unlayered fixture has no ring directories", () => {
    const ctx = createCtx(TS_MODULE, path.join(FIXTURES, "unlayered"), defaultConfig());
    expect(hasAnyRing(ctx)).toBe(false);
  });

  it("the smell scan finds every seeded smell", () => {
    const ctx = createCtx(TS_MODULE, path.join(FIXTURES, "unlayered"), defaultConfig());
    const found = smellScan(ctx);
    const ids = ruleIds(found);
    for (const expected of ["CA-05", "CA-06", "CA-08", "CA-10", "CA-12", "CA-17"]) {
      expect(ids.has(expected), `missing ${expected}; got ${JSON.stringify([...ids])}`).toBe(true);
    }
  });

  it("a layered fixture is not treated as unlayered", () => {
    const ctx = createCtx(TS_MODULE, path.join(FIXTURES, "clean_ok"), defaultConfig());
    expect(hasAnyRing(ctx)).toBe(true);
  });

  it("a lone utils/ dir (plus unregistered routes/, db/) is not treated as layered", () => {
    // Part A regression: matches the Python kit's `unlayered_lone_utils` fixture.
    const ctx = createCtx(TS_MODULE, path.join(FIXTURES, "unlayered_lone_utils"), defaultConfig());
    expect(hasAnyRing(ctx)).toBe(false);
  });

  it("its smell scan has no RP-1 and dedupes the CA-09 double-pattern-match line", () => {
    const ctx = createCtx(TS_MODULE, path.join(FIXTURES, "unlayered_lone_utils"), defaultConfig());
    const found = smellScan(ctx);
    expect(ruleIds(found).has("RP-1")).toBe(false);
    const ca09Hits = found.filter(
      (f) => f.ruleId === "CA-09" && f.path.endsWith("routes/a.ts") && f.line === 4,
    );
    expect(ca09Hits.length, JSON.stringify(ca09Hits)).toBe(1);
  });
});

// ---- CLI contract (subprocess, exercises argv parsing + exit codes + --format json) ----

function runCli(...args: string[]): { status: number | null; stdout: string; stderr: string } {
  const result = spawnSync(process.execPath, [ARCH_CHECKS_PATH, ...args], { encoding: "utf8" });
  return { status: result.status, stdout: result.stdout, stderr: result.stderr };
}

describe("CLI contract", () => {
  it("exits 1 on a violating fixture", () => {
    const result = runCli("--root", path.join(FIXTURES, "ca06_free_function"));
    expect(result.status, result.stderr).toBe(1);
    expect(result.stdout).toContain("CA-06");
  });

  it("exits 0 on the clean fixture", () => {
    const result = runCli("--root", path.join(FIXTURES, "clean_ok"));
    expect(result.status, result.stderr).toBe(0);
    expect(result.stdout).not.toContain("FAIL");
  });

  it("reports the unlayered header and --format json", () => {
    const result = runCli("--root", path.join(FIXTURES, "unlayered"), "--format", "json");
    expect(result.status, result.stderr).toBe(1);
    const body = JSON.parse(result.stdout) as { header: string; findings: unknown[] };
    expect(body.header.startsWith("unlayered: smell scan")).toBe(true);
    expect(body.findings.length).toBeGreaterThan(0);
  });

  it("a report larger than a pipe buffer arrives whole (exitCode, not exit())", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "cli-large-report-"));
    fs.cpSync(path.join(FIXTURES, "ca06_free_function"), root, { recursive: true });
    const freeFunctions = Array.from(
      { length: 1500 },
      (_, i) => `export function freeHelper${i}(x: number): number {\n  return x;\n}\n`,
    );
    fs.writeFileSync(path.join(root, "src", "use-cases", "bad.ts"), freeFunctions.join(""));
    const result = runCli("--root", root, "--format", "json");
    expect(result.status, result.stderr).toBe(1);
    expect(result.stdout.length).toBeGreaterThan(128 * 1024);
    const findings = JSON.parse(result.stdout) as Finding[];
    expect(findings.length).toBe(1500);
    expect(new Set(findings.map((f) => f.ruleId))).toEqual(new Set(["CA-06"]));
  });
});

// ---- zod is allowed in every ring (thirdpartyAllowEverywhere, RP-2 global, mirrors the Python
// kit's pydantic selftest) ----

describe("everywhere-allowed libraries", () => {
  it("zod is allowed in every ring", () => {
    expect(runAll(path.join(FIXTURES, "everywhere_allow_ok"))).toEqual([]);
  });

  it("zod survives a config that replaces the per-ring lists", () => {
    const config: Config = { ...defaultConfig(), thirdpartyAllow: {} };
    expect(runAll(path.join(FIXTURES, "everywhere_allow_ok"), config)).toEqual([]);
  });

  it("a restricted sibling library (pg) is still flagged by CA-02/CA-03/CA-07", () => {
    const found = runAll(path.join(FIXTURES, "everywhere_allow_restricted"));
    expect(ruleIds(found)).toEqual(new Set(["CA-02", "CA-03", "CA-07"]));
  });
});

// ---- CA-23 placement-manifest: the fixtures share clean_ok's tree and this table ----

const CA23_PLACEMENTS: Placement[] = [
  { glob: "src/bootstrap/container-builder.ts", role: "composition root", classNames: "ContainerBuilder" },
  { glob: "src/utils/*.ts", role: "utils", classNames: null },
  { glob: "src/domain/*.ts", role: "entity", classNames: "[A-Z][A-Za-z0-9]*" },
  { glob: "src/use-cases/ports/*-port.ts", role: "port", classNames: "[A-Z][A-Za-z0-9]*(Port|Record)" },
  { glob: "src/use-cases/*.ts", role: "interactor", classNames: "[A-Z][A-Za-z0-9]*" },
  { glob: "src/interfaces/*.ts", role: "handler", classNames: "[A-Z][A-Za-z0-9]*Handler" },
  { glob: "src/infrastructure/providers/*.ts", role: "provider", classNames: "[A-Z][A-Za-z0-9]*Adapter" },
  { glob: "src/infrastructure/repositories/*-repository.ts", role: "repository", classNames: "[A-Z][A-Za-z0-9]*Repository" },
];

function ca23Config(placements: Placement[] = CA23_PLACEMENTS): Config {
  return { ...defaultConfig(), placements };
}

function ca23Shape(found: Finding[]): Array<[string, string, string]> {
  return found.map((f) => [f.ruleId, f.path, f.fix]);
}

describe("CA-23 placement-manifest", () => {
  it("globs: * stays in one segment, ** spans any depth", () => {
    expect(globToRegExp("src/a/*.ts").test("src/a/x.ts")).toBe(true);
    expect(globToRegExp("src/a/*.ts").test("src/a/b/x.ts")).toBe(false);
    expect(globToRegExp("src/**/*.ts").test("src/x.ts")).toBe(true);
    expect(globToRegExp("src/**/*.ts").test("src/a/b/x.ts")).toBe(true);
    expect(globToRegExp("src/a.ts").test("src/aXts")).toBe(false);
  });

  it("the template CLI on its own root uses projectConfig (CA-23 adopted, green)", () => {
    const result = runCli("--root", path.join(SKILL_ROOT, "templates", "typescript"));
    expect(result.status, result.stdout + result.stderr).toBe(0);
    expect(result.stdout).not.toContain("CA-23");
  });

  it("the clean tree with a table covering it yields nothing", () => {
    expect(runAll(path.join(FIXTURES, "clean_ok"), ca23Config())).toEqual([]);
  });

  it("the kit default is not adopted: null, and a foreign-repo CLI audit prints N/A", () => {
    expect(defaultConfig().placements).toEqual([]);
    const ctx = createCtx(TS_MODULE, path.join(FIXTURES, "clean_ok"), defaultConfig());
    expect(MECHANICAL_CHECKS["CA-23"]?.(ctx)).toBeNull();
    const result = runCli("--root", path.join(FIXTURES, "clean_ok"));
    expect(result.stdout).toContain("N/A   CA-23  not adopted by this project");
  });

  it("(a) a file no placement matches", () => {
    const found = runAll(path.join(FIXTURES, "ca23_unplaced_file"), ca23Config());
    expect(ca23Shape(found)).toEqual([
      [
        "CA-23",
        "src/use-cases/ports/sweep/cursor.ts",
        "no placement matches — find the row in the project's placement table; if none fits, STOP and ask. Never add a broad pattern to make this pass",
      ],
    ]);
  });

  it("(a) generated dirs are skipped", () => {
    const config = { ...ca23Config(), generatedDirs: ["use-cases/ports/sweep"] };
    expect(runAll(path.join(FIXTURES, "ca23_unplaced_file"), config)).toEqual([]);
  });

  it("(b) an exported type whose name does not fit its placement; unexported names unchecked", () => {
    const found = runAll(path.join(FIXTURES, "ca23_misnamed_type"), ca23Config());
    expect(ca23Shape(found)).toEqual([
      ["CA-23", "src/infrastructure/repositories/cursor-repository.ts", "rename it or move it to the directory its role belongs in"],
    ]);
    expect(found[0]?.symbol).toBe("CursorStore");
  });

  it("first match wins: a broad row above the tight one hides (b) — which is why broad rows are banned", () => {
    const broadFirst = [{ glob: "src/**/*.ts", role: "anything", classNames: null }, ...CA23_PLACEMENTS];
    const found = runAll(path.join(FIXTURES, "ca23_misnamed_type"), ca23Config(broadFirst));
    // only the now-dead tight rows remain
    expect(new Set(found.map((f) => f.fix))).toEqual(new Set(["delete the dead placement"]));
  });

  it("(c) a top-level type with a banned suffix, exported or not", () => {
    const found = runAll(path.join(FIXTURES, "ca23_banned_suffix"), ca23Config());
    expect(ca23Shape(found)).toEqual([
      ["CA-23", "src/interfaces/sweep-handler.ts", "a loop that fires a use case is a *Timer/*Consumer in interfaces/<trigger>/"],
    ]);
    expect(found[0]?.symbol).toBe("SweepScheduler");
  });

  it("(d) a placement matching no file", () => {
    const dead = { glob: "src/interfaces/scheduling/*-timer.ts", role: "timer", classNames: "[A-Z][A-Za-z0-9]*Timer" };
    const found = runAll(path.join(FIXTURES, "clean_ok"), ca23Config([...CA23_PLACEMENTS, dead]));
    expect(ca23Shape(found)).toEqual([["CA-23", "src/interfaces/scheduling/*-timer.ts", "delete the dead placement"]]);
  });

  it("CA-23 is S3 and reports under the placement-manifest slug", () => {
    const found = runAll(path.join(FIXTURES, "ca23_unplaced_file"), ca23Config());
    expect(found.every((f) => f.name === "placement-manifest")).toBe(true);
    expect(SEVERITY["CA-23"]).toBe("S3");
  });
});

// ---- CA-23 under the template's OWN manifest: interactors and policies are separate homes ----

describe("CA-23 template manifest: interactor dir vs policies/ dir", () => {
  const TEMPLATE_ROOT = path.join(SKILL_ROOT, "templates", "typescript");

  /** A throwaway copy of the template's src/ + tsconfig with one extra file injected. */
  function templateWith(relFile: string, body: string): string {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "ca23-template-"));
    fs.cpSync(path.join(TEMPLATE_ROOT, "src"), path.join(root, "src"), { recursive: true });
    fs.copyFileSync(path.join(TEMPLATE_ROOT, "tsconfig.json"), path.join(root, "tsconfig.json"));
    fs.mkdirSync(path.dirname(path.join(root, relFile)), { recursive: true });
    fs.writeFileSync(path.join(root, relFile), body, "utf8");
    return root;
  }

  function ca23Only(root: string): Array<[string, string, string]> {
    try {
      return runAll(root, projectConfig()).map((f) => [f.ruleId, f.path, f.symbol]);
    } finally {
      fs.rmSync(root, { recursive: true, force: true });
    }
  }

  it("the policies row precedes the interactor row (first match wins)", () => {
    const globs = projectConfig().placements.map((p) => p.glob);
    expect(globs.indexOf("src/use-cases/*/policies/*.ts")).toBeGreaterThanOrEqual(0);
    expect(globs.indexOf("src/use-cases/*/policies/*.ts")).toBeLessThan(globs.indexOf("src/use-cases/*/*.ts"));
  });

  it("a policy-named class in the interactor dir fails", () => {
    const root = templateWith(
      "src/use-cases/greetings/farewell-renderer.ts",
      "export class FarewellRenderer {\n  render(): string {\n    return \"bye\";\n  }\n}\n",
    );
    expect(ca23Only(root)).toEqual([["CA-23", "src/use-cases/greetings/farewell-renderer.ts", "FarewellRenderer"]]);
  });

  it("an interactor-named class in policies/ fails", () => {
    const root = templateWith(
      "src/use-cases/greetings/policies/create-farewell.ts",
      "export class CreateFarewell {\n  execute(): string {\n    return \"bye\";\n  }\n}\n",
    );
    expect(ca23Only(root)).toEqual([["CA-23", "src/use-cases/greetings/policies/create-farewell.ts", "CreateFarewell"]]);
  });

  it("the category word is not a role noun: *Policy in policies/ fails", () => {
    const root = templateWith(
      "src/use-cases/greetings/policies/farewell-policy.ts",
      "export class FarewellPolicy {\n  render(): string {\n    return \"bye\";\n  }\n}\n",
    );
    expect(ca23Only(root)).toEqual([["CA-23", "src/use-cases/greetings/policies/farewell-policy.ts", "FarewellPolicy"]]);
  });
});

// ---- CA-24 sources-are-tracked: git-init'd tmp copies of clean_ok ----

const HAS_GIT = spawnSync("git", ["--version"]).status === 0;

function gitRepoFromClean(gitignore: string | null): string {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ca24-tracked-"));
  fs.cpSync(path.join(FIXTURES, "clean_ok"), root, { recursive: true });
  spawnSync("git", ["init", "-q"], { cwd: root });
  if (gitignore !== null) fs.writeFileSync(path.join(root, ".gitignore"), gitignore);
  return root;
}

describe.skipIf(!HAS_GIT)("CA-24 sources-are-tracked", () => {
  it("a source file under an ignored `build` dir fails, naming the path and the .gitignore line", () => {
    const root = gitRepoFromClean("build\n");
    const buildDir = path.join(root, "src", "infrastructure", "providers", "build");
    fs.mkdirSync(buildDir);
    fs.writeFileSync(path.join(buildDir, "build-info-adapter.ts"), "export class BuildInfoAdapter {}\n");
    const ignored = "src/infrastructure/providers/build/build-info-adapter.ts";
    expect(runAll(root).map((f) => [f.ruleId, f.name, f.path, f.what, f.fix])).toEqual([
      [
        "CA-24",
        "sources-are-tracked",
        ignored,
        `\`${ignored}\` is ignored by \`.gitignore:1:build\``,
        "rename the package after what it holds (`build_info`, not `build`) or narrow the .gitignore pattern",
      ],
    ]);
  });

  it("an ignored build file (package.json) fails too", () => {
    const root = gitRepoFromClean("package.json\n");
    fs.writeFileSync(path.join(root, "package.json"), "{}\n");
    expect(runAll(root).map((f) => [f.ruleId, f.path])).toEqual([["CA-24", "package.json"]]);
  });

  it("a clean git repo passes (a `!pattern` re-include is not a hit)", () => {
    const root = gitRepoFromClean("*.log\n!src/domain/ok.ts\n");
    const ctx = createCtx(TS_MODULE, root, defaultConfig());
    expect(MECHANICAL_CHECKS["CA-24"]?.(ctx)).toEqual([]);
  });

  it("a non-git dir is N/A (null) and the CLI prints N/A", () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), "ca24-nogit-"));
    fs.cpSync(path.join(FIXTURES, "clean_ok"), root, { recursive: true });
    const ctx = createCtx(TS_MODULE, root, defaultConfig());
    expect(MECHANICAL_CHECKS["CA-24"]?.(ctx)).toBeNull();
    expect(runCli("--root", root).stdout).toContain("N/A   CA-24  not adopted by this project");
  });

  it("CA-24 is S4", () => {
    expect(SEVERITY["CA-24"]).toBe("S4");
  });
});

// ---- CA-25 named-predicates-over-negated-compounds ----

function ca25Findings(body: string, config: Config = defaultConfig()): Array<[string, number, string]> {
  const root = cleanRepoWith(
    "domain/guard.ts",
    `export class Guard {\n  constructor(private readonly a: number, private readonly b: number) {}\n  check(n: number, m: number, s: number, x: number): boolean {\n    const a = this.a > 0;\n    const b = this.b > 0;\n    return ${body};\n  }\n}\n`,
  );
  return runAll(root, config).map((f) => [f.ruleId, f.line, f.what]);
}

describe("CA-25 named-predicates-over-negated-compounds", () => {
  for (const body of ["!(a && b)", "!(a || b)", "!((a || b))"]) {
    it(`\`${body}\` fails`, () => {
      expect(ca25Findings(body)).toEqual([["CA-25", 6, "`!(...)` over an &&/||"]]);
    });
  }

  for (const body of ["!a || !b", "n < m && !s", "!x", "!(n < m)"]) {
    it(`\`${body}\` passes`, () => {
      expect(ca25Findings(body)).toEqual([]);
    });
  }

  it("negatedCompoundCheck: false reports N/A (null)", () => {
    const config = { ...defaultConfig(), negatedCompoundCheck: false };
    expect(ca25Findings("!(a && b)", config)).toEqual([]);
    const root = cleanRepoWith("domain/guard.ts", "export const g = (a: number, b: number): boolean => !(a && b);\n");
    expect(MECHANICAL_CHECKS["CA-25"]?.(createCtx(TS_MODULE, root, config))).toBeNull();
  });

  it("is on by default at S4 with the fix text", () => {
    expect(defaultConfig().negatedCompoundCheck).toBe(true);
    expect(SEVERITY["CA-25"]).toBe("S4");
    const root = cleanRepoWith("domain/guard.ts", "export const g = (a: number, b: number): boolean => !(a && b);\n");
    const hit = runAll(root).find((f) => f.ruleId === "CA-25");
    expect(hit?.fix).toBe("extract a named predicate (`while (!this.drained())`); never De Morgan it into `!a || !b`");
  });
});

// ---- CA-30 no-flag-arguments ----

const CA30_FIX = "pass what the flag was worked out from, a named value, or split the function in two (CA-30)";

type Ca30Row = [ruleId: string, path: string, line: number, what: string, fix: string];

function ca30Findings(relFile: string, text: string, config: Config = defaultConfig()): Ca30Row[] {
  const root = cleanRepoWith(relFile, text);
  return runAll(root, config).map((f) => [f.ruleId, f.path, f.line, f.what, f.fix]);
}

function ca30Expected(relFile: string, line: number, fn: string, ...parameters: string[]): Ca30Row[] {
  return parameters.map((p) => ["CA-30", `src/${relFile}`, line, `\`${fn}\` takes the boolean parameter \`${p}\``, CA30_FIX]);
}

/** A domain class whose `member` starts at line 4. */
function errorRules(member: string): string {
  return `export class ErrorRules {\n  constructor(private readonly limit: number) {}\n\n${member}\n}\n`;
}

/** `ErrorRules` with a `decide` method taking `parameters`. */
function decideMethod(parameters: string, head = "decide"): string {
  return errorRules(`  ${head}(${parameters}): string {\n    return String(this.limit);\n  }`);
}

describe("CA-30 no-flag-arguments", () => {
  const flaggedParameters: Array<[parameters: string, flagged: string[]]> = [
    ["applierError: Error, runWasCancelled: boolean", ["runWasCancelled"]],
    ["applierError: Error, runWasCancelled?: boolean", ["runWasCancelled"]],
    ["applierError: Error, runWasCancelled: boolean | undefined", ["runWasCancelled"]],
    ["applierError: Error, runWasCancelled: null | boolean", ["runWasCancelled"]],
    ["applierError: Error, runWasCancelled: boolean | null | undefined", ["runWasCancelled"]],
    ["applierError: Error, retry = true", ["retry"]],
    ["applierError: Error, strict: unknown = false", ["strict"]],
    ["linked: boolean, applierError: Error, refused = false", ["linked", "refused"]],
  ];
  for (const [parameters, flagged] of flaggedParameters) {
    it(`a method taking \`${parameters}\` fails once per boolean parameter`, () => {
      expect(ca30Findings("domain/error-rules.ts", decideMethod(parameters))).toEqual(
        ca30Expected("domain/error-rules.ts", 4, "ErrorRules.decide", ...flagged),
      );
    });
  }

  it("a private async method and a static method fail", () => {
    for (const head of ["private async decide", "static decide"]) {
      const source = decideMethod("applierError: Error, runWasCancelled: boolean", head).replace("this.limit", "applierError");
      expect(ca30Findings("domain/error-rules.ts", source)).toEqual(
        ca30Expected("domain/error-rules.ts", 4, "ErrorRules.decide", "runWasCancelled"),
      );
    }
  });

  it("an arrow function that initialises a class property fails", () => {
    const member = "  readonly decide = (applierError: Error, runWasCancelled: boolean): string => String(applierError);";
    expect(ca30Findings("domain/error-rules.ts", errorRules(member))).toEqual(
      ca30Expected("domain/error-rules.ts", 4, "ErrorRules.decide", "runWasCancelled"),
    );
  });

  it("a constructor parameter property fails at the constructor's line", () => {
    const source =
      "export class StrictRules {\n  constructor(\n    private readonly limit: number,\n    private readonly strict: boolean,\n  ) {}\n}\n";
    expect(ca30Findings("domain/strict-rules.ts", source)).toEqual(
      ca30Expected("domain/strict-rules.ts", 2, "StrictRules.constructor", "strict"),
    );
  });

  it("a method signature of an interface and of a type literal fails", () => {
    const iface = "export interface RunGate {\n  name(): string;\n  allow(runWasCancelled: boolean): string;\n}\n";
    expect(ca30Findings("use-cases/ports/run-gate.ts", iface)).toEqual(
      ca30Expected("use-cases/ports/run-gate.ts", 3, "RunGate.allow", "runWasCancelled"),
    );
    const literal = "export type RunGate = {\n  allow(runWasCancelled?: boolean): string;\n};\n";
    expect(ca30Findings("use-cases/ports/run-gate.ts", literal)).toEqual(
      ca30Expected("use-cases/ports/run-gate.ts", 2, "RunGate.allow", "runWasCancelled"),
    );
  });

  it("a function declaration fails", () => {
    const source =
      "/** Decides. */\nexport function decide(applierError: Error, runWasCancelled: boolean): string {\n  return String(applierError) + String(runWasCancelled);\n}\n";
    expect(ca30Findings("utils/decide.ts", source)).toEqual(ca30Expected("utils/decide.ts", 2, "decide", "runWasCancelled"));
  });

  it("an arrow function or a function expression assigned to a const fails", () => {
    const arrow = "export const decide = (applierError: Error, runWasCancelled: boolean): string => String(applierError);\n";
    expect(ca30Findings("utils/decide.ts", arrow)).toEqual(ca30Expected("utils/decide.ts", 1, "decide", "runWasCancelled"));
    const expression = "export const decide = function (applierError: Error, retry = false): string {\n  return String(applierError) + String(retry);\n};\n";
    expect(ca30Findings("utils/decide.ts", expression)).toEqual(ca30Expected("utils/decide.ts", 1, "decide", "retry"));
  });

  const notFlagged: Array<[shape: string, member: string]> = [
    ["a boolean result", "  holds(): boolean {\n    return this.limit > 0;\n  }"],
    ["a boolean class field", "  private closed = false;\n  readonly strict: boolean = true;\n\n  close(): void {\n    this.closed = true;\n  }"],
    ["a function-typed parameter that takes a boolean", "  each(visit: (open: boolean) => void): void {\n    visit(this.limit > 0);\n  }"],
    [
      "a callback written inline as an argument",
      "  count(flags: readonly boolean[]): number {\n    return flags.filter((flag: boolean, _index: number, _all: boolean[], strict = true) => flag && strict).length + this.limit;\n  }",
    ],
    [
      "closures inside a method body",
      "  toggle(): boolean {\n    const flip = (open: boolean): boolean => !open;\n    function pick(strict = false): boolean {\n      return strict;\n    }\n    return flip(pick()) && this.limit > 0;\n  }",
    ],
    ["a set accessor", "  get strict(): boolean {\n    return this.limit > 0;\n  }\n\n  set strict(value: boolean) {\n    void value;\n  }"],
    [
      "parameters that are not boolean",
      "  pick(mode: boolean | string, count?: number, start = 0, ...flags: boolean[]): string {\n    return String(mode) + String(count ?? start) + String(flags.length + this.limit);\n  }",
    ],
  ];
  for (const [shape, member] of notFlagged) {
    it(`${shape} passes`, () => {
      expect(ca30Findings("domain/error-rules.ts", errorRules(member))).toEqual([]);
    });
  }

  it("a record's boolean fields and function-typed property pass", () => {
    const source =
      "export interface RunState {\n  readonly cancelled: boolean;\n  readonly linked?: boolean;\n  readonly onDone: (ok: boolean) => void;\n}\n";
    expect(ca30Findings("use-cases/ports/run-state.ts", source)).toEqual([]);
  });

  it("a callback written inline at module level passes", () => {
    const source = "export const OPEN: readonly boolean[] = [true, false].filter((open: boolean, _index: number, _all: boolean[], strict = true) => open && strict);\n";
    expect(ca30Findings("utils/open.ts", source)).toEqual([]);
  });

  it("flagArgumentCheck: false reports N/A (null)", () => {
    const config = { ...defaultConfig(), flagArgumentCheck: false };
    const source = decideMethod("applierError: Error, runWasCancelled: boolean");
    expect(ca30Findings("domain/error-rules.ts", source, config)).toEqual([]);
    const root = cleanRepoWith("domain/error-rules.ts", source);
    expect(MECHANICAL_CHECKS["CA-30"]?.(createCtx(TS_MODULE, root, config))).toBeNull();
    const configFile = path.join(root, "arch-overrides.json");
    fs.writeFileSync(configFile, JSON.stringify({ flagArgumentCheck: false }));
    const off = runCli("--root", root, "--config", configFile);
    expect(off.status, off.stderr).toBe(0);
    expect(off.stdout).toContain("N/A   CA-30  not adopted by this project");
    const on = runCli("--root", root);
    expect(on.status, on.stderr).toBe(1);
    expect(on.stdout).toContain("FAIL  CA-30 no-flag-arguments  src/domain/error-rules.ts:4");
    expect(on.stdout).toContain("what: `ErrorRules.decide` takes the boolean parameter `runWasCancelled`");
  });

  it("is on by default at S4", () => {
    expect(defaultConfig().flagArgumentCheck).toBe(true);
    expect(SEVERITY["CA-30"]).toBe("S4");
  });

  it("an exception entry silences one function only", () => {
    // A method that must keep its boolean parameter (an outside interface declares it) is listed
    // in the exceptions with its reason and owner.
    const member =
      "  decide(runWasCancelled: boolean): string {\n    return String(this.limit);\n  }\n\n  allow(strict: boolean): string {\n    return String(this.limit);\n  }";
    const config: Config = {
      ...defaultConfig(),
      archExceptions: [
        {
          rule: "CA-30",
          path: "src/domain/error-rules.ts:ErrorRules.decide",
          reason: "an outside interface declares decide(boolean)",
          owner: "selftest",
        },
      ],
    };
    expect(ca30Findings("domain/error-rules.ts", errorRules(member), config)).toEqual(
      ca30Expected("domain/error-rules.ts", 8, "ErrorRules.allow", "strict"),
    );
  });
});

// ---- CA-07 sibling repositories ----

function repositoriesRepo(files: Record<string, string>): string {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ca07-siblings-"));
  fs.cpSync(path.join(FIXTURES, "clean_ok"), root, { recursive: true });
  for (const [rel, text] of Object.entries(files)) {
    const full = path.join(root, "src", "infrastructure", rel);
    fs.mkdirSync(path.dirname(full), { recursive: true });
    fs.writeFileSync(full, text);
  }
  return root;
}

const OPENSEARCH_REPO = "export class OpenSearchHitRepository {\n  constructor(private readonly size: number) {}\n}\n";
const POSTGRES_HELPER = "export class RowMapper {\n  constructor(private readonly table: string) {}\n}\n";

describe("CA-07 a repository never imports a sibling repository", () => {
  it("repositories/postgres importing repositories/opensearch fails", () => {
    const root = repositoriesRepo({
      "repositories/opensearch/open-search-hit-repository.ts": OPENSEARCH_REPO,
      "repositories/postgres/postgres-log-repository.ts":
        `import { OpenSearchHitRepository } from "../opensearch/open-search-hit-repository";\n\nexport class PostgresLogRepository {\n  constructor(private readonly hits: OpenSearchHitRepository) {}\n}\n`,
    });
    expect(runAll(root).map((f) => [f.ruleId, f.path, f.line, f.what, f.fix])).toEqual([
      [
        "CA-07",
        "src/infrastructure/repositories/postgres/postgres-log-repository.ts",
        1,
        "repository `postgres` imports sibling repository `opensearch`",
        "needing another store's capability → a narrow interface owned by the consumer, satisfied structurally " +
          "by the concrete repository, wired in bootstrap",
      ],
    ]);
  });

  it("a type-only import of a sibling repository fails too", () => {
    const root = repositoriesRepo({
      "repositories/opensearch/open-search-hit-repository.ts": OPENSEARCH_REPO,
      "repositories/postgres/postgres-log-repository.ts":
        `import type { OpenSearchHitRepository } from "../opensearch/open-search-hit-repository";\n\nexport class PostgresLogRepository {\n  constructor(private readonly hits: OpenSearchHitRepository) {}\n}\n`,
    });
    expect(runAll(root).map((f) => [f.ruleId, f.line, f.what])).toEqual([
      ["CA-07", 1, "repository `postgres` imports sibling repository `opensearch`"],
    ]);
  });

  it("a repository importing its own store subdir passes", () => {
    const root = repositoriesRepo({
      "repositories/postgres/row-mapper.ts": POSTGRES_HELPER,
      "repositories/postgres/postgres-log-repository.ts":
        `import { RowMapper } from "./row-mapper";\n\nexport class PostgresLogRepository {\n  constructor(private readonly rows: RowMapper) {}\n}\n`,
    });
    expect(runAll(root)).toEqual([]);
  });

  it("a repository importing a provider passes", () => {
    const root = repositoriesRepo({
      "repositories/postgres/postgres-log-repository.ts":
        `import { OkAdapter } from "../../providers/ok";\n\nexport class PostgresLogRepository {\n  constructor(private readonly ok: OkAdapter) {}\n}\n`,
    });
    expect(runAll(root)).toEqual([]);
  });

  it("repositories-root files belong to no store: importing one, or from one, passes", () => {
    const root = repositoriesRepo({
      "repositories/opensearch/open-search-hit-repository.ts": OPENSEARCH_REPO,
      "repositories/postgres/postgres-log-repository.ts":
        `import { OkRepository } from "../ok-repository";\n\nexport class PostgresLogRepository {\n  constructor(private readonly ok: OkRepository) {}\n}\n`,
      "repositories/composite-repository.ts":
        `import { OpenSearchHitRepository } from "./opensearch/open-search-hit-repository";\n\nexport class CompositeRepository {\n  constructor(private readonly hits: OpenSearchHitRepository) {}\n}\n`,
    });
    expect(runAll(root)).toEqual([]);
  });
});
