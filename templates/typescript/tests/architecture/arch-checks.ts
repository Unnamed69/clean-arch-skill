/**
 * Clean Architecture checks for TypeScript — one dependency ("typescript", resolved at runtime
 * from the target repo's node_modules, falling back to the skill's own copy).
 *
 * Runs standalone under Node's built-in type stripping:
 *   node tests/architecture/arch-checks.ts --root <repo>
 * No build step, no ts-node, no bundler. This file is ERASABLE-ONLY TypeScript on purpose (Node's
 * stripper does not down-level syntax, only erase type annotations): no enums, no namespaces, no
 * parameter properties anywhere in THIS file. Relative imports use explicit .ts extensions
 * because Node's ESM loader does not do extension-less resolution.
 *
 * Mirrors `templates/python/tests/architecture/arch_checks.py` rule-for-rule and section-for-
 * section — read that file's banner comments for the "why" behind a shape; this file only calls
 * out where the TypeScript mechanics differ.
 *
 * Registration points (RP-1..RP-6 and RP-8, `references/enforcement-and-hooks.md`) all live in one place:
 * the object `defaultConfig()` returns, right below. Nothing else in this file is a registration
 * point; every check discovers code by globbing a ring directory.
 */

import { spawnSync } from "node:child_process";
import * as fs from "node:fs";
import * as path from "node:path";
import * as process from "node:process";
import { createRequire, builtinModules } from "node:module";
import { pathToFileURL, fileURLToPath } from "node:url";

// A structural alias for the compiler-API shape the checks call. We never `import` it statically
// — see `loadTypeScript` — so we only need its TYPE here (erased at runtime, and these imports are
// themselves erasable). Typed against TypeScript 7's `typescript/ast`, plus the classic members
// `loadTypeScript7` shims; at runtime a TypeScript 5.x/6.x module satisfies the same shape.
type TSAst = typeof import("typescript/ast");
type TSModule = TSAst & {
  createSourceFile(
    fileName: string,
    sourceText: string,
    target: TSAst["ScriptTarget"][keyof TSAst["ScriptTarget"]],
    setParentNodes: boolean,
    scriptKind: TSAst["ScriptKind"][keyof TSAst["ScriptKind"]],
  ): TSSourceFile;
  forEachChild<T>(node: TSNode, cbNode: (node: TSNode) => T | undefined): T | undefined;
  isImportCall(node: TSNode): node is import("typescript/ast").CallExpression;
  isStringLiteralLike(node: TSNode): node is import("typescript/ast").StringLiteralLikeNode;
  isMethodSignature: TSAst["isMethodSignatureDeclaration"];
  isPropertySignature: TSAst["isPropertySignatureDeclaration"];
};
type TSNode = import("typescript/ast").Node;
type TSSourceFile = import("typescript/ast").SourceFile;

// =====================================================================================
// Loading the TypeScript compiler API — target repo's node_modules first, then the skill's own.
// =====================================================================================

/**
 * Resolves and imports "typescript" the way a project that audits ANOTHER repo needs to: try the
 * target repo's own dependency tree first (so `--root <repo>` uses THAT repo's compiler and
 * respects its ts version), then fall back to the copy this skill ships for exactly this purpose
 * (`selftest/typescript/node_modules`) so the CLI still works against a repo with no
 * `typescript` installed at all (e.g. a plain JS repo in smell-scan mode, or a TS repo that never
 * ran `npm install`).
 */
export async function loadTypeScript(root: string): Promise<TSModule> {
  const attempts: string[] = [];

  const tryFrom = async (baseDir: string): Promise<TSModule | null> => {
    try {
      const req = createRequire(path.join(baseDir, "package.json"));
      const resolved = req.resolve("typescript");
      const mod = (await import(pathToFileURL(resolved).href)) as { default?: TSModule } & TSModule;
      const candidate = (mod.default ?? mod) as TSModule;
      if (typeof candidate?.createSourceFile === "function" && typeof candidate?.SyntaxKind === "object") {
        return candidate; // TypeScript 5.x/6.x: the classic in-process Compiler API.
      }
      // TypeScript 7+ (the Go-based rewrite): the main entry is a `version.cjs` stub; the AST
      // lives at `typescript/ast` and parsing goes through `typescript/sync`'s API client.
      const native = await loadTypeScript7(req);
      if (native) return native;
      attempts.push(
        `${baseDir}: resolved "typescript" but found neither the classic Compiler API ` +
          "(createSourceFile/SyntaxKind) nor the TypeScript 7 `typescript/ast` + `typescript/sync` entries.",
      );
      return null;
    } catch (err) {
      attempts.push(`${baseDir}: ${(err as Error).message}`);
      return null;
    }
  };

  const fromTarget = await tryFrom(root);
  if (fromTarget) return fromTarget;

  const here = path.dirname(fileURLToPath(import.meta.url));
  const skillFallback = path.resolve(here, "..", "..", "..", "..", "selftest", "typescript");
  const fromSkill = await tryFrom(skillFallback);
  if (fromSkill) return fromSkill;

  throw new Error(
    `could not resolve a usable "typescript" (^5.9 or >=7.1) from ${root} or the ` +
      `skill's fallback copy at ${skillFallback}.\n${attempts.join("\n")}`,
  );
}

/**
 * Adapts TypeScript 7's `typescript/ast` + `typescript/sync` to the subset of the classic
 * Compiler API this file calls, so every check below stays version-agnostic. Parsing runs in a
 * tsgo child process spawned on the first `createSourceFile` and closed on process exit; the
 * returned SourceFile is a full in-memory tree (parent pointers, getText/getStart, flags).
 * Returns null when `typescript/ast` / `typescript/sync` are absent (not TypeScript 7).
 */
async function loadTypeScript7(req: NodeJS.Require): Promise<TSModule | null> {
  let astPath: string;
  let syncPath: string;
  try {
    astPath = req.resolve("typescript/ast");
    syncPath = req.resolve("typescript/sync");
  } catch {
    return null;
  }
  // Untyped on purpose: this file type-checks against whichever "typescript" the project pins.
  const ast = (await import(pathToFileURL(astPath).href)) as Record<string, any>;
  const sync = (await import(pathToFileURL(syncPath).href)) as Record<string, any>;
  if (typeof ast.SyntaxKind !== "object" || typeof sync.API !== "function") return null;

  let client: { createSourceFile(name: string, text: string, opts?: object): { sourceFile: unknown }; close(): void } | null =
    null;
  const getClient = (): NonNullable<typeof client> => {
    if (!client) {
      const created = new sync.API({ cwd: process.cwd() });
      client = created;
      globalThis.process.once("exit", () => {
        try {
          created.close();
        } catch {
          // Best effort: the child exits with us either way.
        }
      });
    }
    return client!;
  };

  const SK = ast.SyntaxKind;
  const shim: Record<string, unknown> = {
    ...ast,
    createSourceFile: (fileName: string, text: string, _target?: unknown, _setParents?: unknown, scriptKind?: unknown) =>
      getClient().createSourceFile(fileName, text, scriptKind === undefined ? undefined : { scriptKind }).sourceFile,
    forEachChild: (node: { forEachChild(cb: (n: unknown) => unknown): unknown }, cb: (n: unknown) => unknown) =>
      node.forEachChild(cb),
    // Classic helpers TypeScript 7 dropped or renamed.
    isImportCall: (n: { kind: number; expression?: { kind: number } }) =>
      n.kind === SK.CallExpression && n.expression?.kind === SK.ImportKeyword,
    isStringLiteralLike: (n: { kind: number }) => n.kind === SK.StringLiteral || n.kind === SK.NoSubstitutionTemplateLiteral,
    isMethodSignature: ast.isMethodSignatureDeclaration,
    isPropertySignature: ast.isPropertySignatureDeclaration,
  };
  return shim as unknown as TSModule;
}

// =====================================================================================
// Config — EVERY registration point lives here and nothing else does (RP-1..RP-6, RP-8).
// Override any of it with `--config <json>` (same key names) for a repo whose layout differs.
// =====================================================================================

export interface RingConfig {
  path: string;
  rank: number;
}

export interface ThirdPartyAllowEntry {
  module: string;
  reason: string;
  owner: string;
}

export interface ArchException {
  rule: string;
  path: string;
  reason: string;
  owner: string;
}

// CA-23: one row of the closed-world placement manifest. `glob` is repo-root-relative POSIX
// (`*` never crosses `/`, `**` any depth); `classNames` is a regex source that every exported
// top-level class/interface/type alias/enum in a matching file must fullmatch (null = unchecked).
export interface Placement {
  glob: string;
  role: string;
  classNames: string | null;
}

export interface Config {
  // RP-1: the source root and the ring registry. A directory appearing directly under `srcRoot`
  // that is not a ring's `path` here (and not in `generatedDirs`) fails loudly — see
  // `checkRp1RingRegistry`.
  srcRoot: string;
  archRings: Record<string, RingConfig>;
  // rings at the same rank that may never import each other (CA-01).
  siblingRings: string[][];

  // RP-2: per-ring third-party allow-list. Empty by default — a new third-party import in a
  // restricted ring is a registration point.
  thirdpartyAllow: Record<string, ThirdPartyAllowEntry[]>;

  // RP-2 (global): third-party libs allowed in EVERY ring, utils included — merged into each
  // per-ring list by `Ctx.allowedThirdparty(ring)`, so a `--config` that replaces `thirdpartyAllow`
  // keeps them. Criteria in `references/enforcement-and-hooks.md` §Everywhere-allowed libraries.
  // zod is the one blessed schema/validation library (mirrors the Python kit's `pydantic`).
  thirdpartyAllowEverywhere: ThirdPartyAllowEntry[];

  // RP-3: tolerated exceptions. `path` may be a file or "file:symbol"; matching is a substring
  // match against a finding's "rule path:symbol" key.
  archExceptions: ArchException[];

  // RP-4: the ratchet baseline file (refactor mode only). Lines are "RULE-ID path[:symbol]", no
  // line numbers, `#`-comments allowed. Absent file = no ratchet in force.
  baselineFile: string;

  // RP-5: the wiring module CA-15 scans for `await`/`async`.
  wiringModule: string;
  bootstrapDir: string;
  // CA-15: the feature-factory directory (relative to srcRoot) scanned like the wiring module.
  // Feature factories live here, never at the bootstrap root. Absent dir = nothing to scan.
  factoriesDir: string;

  // RP-6: generated-code directories, exempt from every hand-written-code check, by directory
  // (relative to srcRoot, POSIX separators).
  generatedDirs: string[];

  // CA-22: infrastructure MECHANISM dirs (relative to srcRoot, e.g. "infrastructure/write-behind"):
  // tech-agnostic code shared by repositories. Each entry is a sub-dir of the infrastructure ring,
  // disjoint from providersDir, repositoriesDir, generatedDirs and settingsFile (else a config
  // finding). A file here satisfies CA-22's placement but may import no first-party module outside
  // utils/ (a mechanism knows no store, entity or port) and no third-party package off
  // thirdpartyAllowEverywhere; only repositories and bootstrap may import it. A declared dir that
  // matches no file fails loudly. Empty by default.
  mechanismDirs: string[];

  // The one free function/arrow CA-06 allow-lists besides utils/ and generated dirs.
  entrypoint: string; // relative to repo root, POSIX separators, e.g. "src/main.ts"
  entrypointFunction: string;

  // Sub-ring paths used by several checks (relative to srcRoot, POSIX separators).
  portsDir: string;
  providersDir: string;
  repositoriesDir: string;

  // CA-08: the settings/env module (relative to repo root) and who may import it.
  settingsFile: string;
  settingsAllowedRings: string[];

  // CA-09: service-locator + module-global-state spellings, zero allow-list by design.
  serviceLocatorPatterns: string[];

  // CA-12/CA-13 scope.
  contractOwningRings: string[];
  nullableCollaboratorRings: string[];

  // CA-14: the provider/lifecycle method names the composition root may always call.
  lifecycleMethods: string[];

  // CA-15: remote-compile call names banned under bootstrap/ (property-name match). Empty by
  // default — a project names its own.
  remoteCompileNames: string[];

  // CA-16: interfaces may not import this ring-relative path prefix directly.
  forbiddenFromInterfaces: string[];

  // CA-18: only checked when a queries dir is configured — the project has opted in to SQL.
  queriesDir: string | null;
  sqlKeywordPattern: string;
  // CA-18 judges only a folder that can run SQL: one in which some file imports a package below
  // (matched on a path segment: "pg" covers "pg/lib/client", not "pg-pool") or a file under
  // `generatedDirs`. A project's config replaces the list: keep the defaults it uses and add its
  // own database library.
  sqlDriverImports: string[];

  // Where to read path aliases (tsconfig `paths`) from, relative to repo root.
  tsconfigPath: string;

  // CA-25: flag `!(a && b)` / `!(a || b)` (a negated compound; extract a named predicate).
  negatedCompoundCheck: boolean;

  // CA-30: flag every boolean parameter of a function, method, constructor or method signature
  // (a `boolean` type, optional or nullable, or a literal true/false default).
  flagArgumentCheck: boolean;

  // CA-23: the closed-world placement manifest — every hand-written file under srcRoot matches
  // exactly one row, first match wins. Empty (the default) = not adopted (N/A), so a foreign-repo
  // audit never floods; this project declares its rows in `PROJECT_PLACEMENTS` (`projectConfig()`).
  // Never a broad catch-all to turn a finding green.
  placements: Placement[];
  // CA-23: top-level type names no file may declare (a loop that fires a use case is a
  // *Timer/*Consumer in interfaces/<trigger>/, not a *Scheduler/*Driver).
  bannedTypeSuffixes: string[];
}

export function defaultConfig(): Config {
  return {
    srcRoot: "src",
    archRings: {
      utils: { path: "utils", rank: 0 },
      domain: { path: "domain", rank: 1 },
      "use-cases": { path: "use-cases", rank: 2 },
      interfaces: { path: "interfaces", rank: 3 },
      infrastructure: { path: "infrastructure", rank: 3 },
      bootstrap: { path: "bootstrap", rank: 4 },
    },
    siblingRings: [["interfaces", "infrastructure"]],
    thirdpartyAllow: {
      domain: [],
      "use-cases": [],
      interfaces: [
        { module: "fastify", reason: "the web framework interfaces is allowed to speak", owner: "template" },
        { module: "fastify-plugin", reason: "fastify's plugin helper", owner: "template" },
        { module: "zod", reason: "request/response schemas are declarative", owner: "template" },
      ],
      "infrastructure.repositories": [],
    },
    thirdpartyAllowEverywhere: [
      { module: "zod", reason: "schema validation + inferred record types; pure, no I/O", owner: "skill default" },
    ],
    archExceptions: [],
    baselineFile: "arch-baseline.txt",
    wiringModule: "src/bootstrap/container-builder.ts",
    bootstrapDir: "bootstrap",
    factoriesDir: "bootstrap/factories",
    generatedDirs: [],
    mechanismDirs: [],
    entrypoint: "src/main.ts",
    entrypointFunction: "main",
    portsDir: "use-cases/ports",
    providersDir: "infrastructure/providers",
    repositoriesDir: "infrastructure/repositories",
    settingsFile: "src/infrastructure/env.ts",
    settingsAllowedRings: ["bootstrap"],
    serviceLocatorPatterns: [
      String.raw`\bfastify\.decorate\(`,
      String.raw`\bapp\.locals\b`,
      String.raw`\brequest\.server\.\w+`,
      String.raw`\bglobalThis\.\w+\s*=`,
      String.raw`\bglobal\.\w+\s*=`,
      String.raw`\bContainer\.get\(`,
      String.raw`\bServiceLocator\b`,
    ],
    contractOwningRings: ["domain", "use-cases", "bootstrap"],
    nullableCollaboratorRings: ["domain", "use-cases", "bootstrap", "interfaces"],
    lifecycleMethods: ["open", "close"],
    remoteCompileNames: [],
    forbiddenFromInterfaces: ["use-cases/ports"],
    queriesDir: null,
    sqlKeywordPattern: String.raw`\b(SELECT|INSERT\s+INTO|UPDATE|DELETE\s+FROM|CREATE\s+TABLE|WITH)\b`,
    sqlDriverImports: [
      "pg",
      "pg-pool",
      "postgres",
      "mysql",
      "mysql2",
      "better-sqlite3",
      "sqlite3",
      "node:sqlite",
      "knex",
      "kysely",
      "drizzle-orm",
      "typeorm",
      "sequelize",
      "@prisma/client",
    ],
    tsconfigPath: "tsconfig.json",
    negatedCompoundCheck: true,
    flagArgumentCheck: true,
    placements: [], // CA-23 not adopted by default; a project supplies its own (projectConfig)
    bannedTypeSuffixes: ["Driver", "Scheduler"],
  };
}

/**
 * CA-23: THIS project's placement manifest — the template's own tree, one row per directory,
 * explicit filenames at the roots, no catch-all. A new kind of file adds one tight row here in
 * the same change.
 */
export const PROJECT_PLACEMENTS: Placement[] = [
  { glob: "src/main.ts", role: "entrypoint", classNames: null },
  { glob: "src/bootstrap/container-builder.ts", role: "composition root", classNames: String.raw`ContainerBuilder(Factories)?` },
  { glob: "src/bootstrap/container.ts", role: "container", classNames: String.raw`Container|ContainerDeps|Lifecycle` },
  { glob: "src/bootstrap/server.ts", role: "server lifecycle", classNames: String.raw`Server` },
  { glob: "src/utils/saga.ts", role: "saga runner (generic control flow, CA-28)", classNames: String.raw`Saga[A-Za-z0-9]*|RetryPolicy` },
  { glob: "src/utils/*.ts", role: "utils (free functions)", classNames: null },
  { glob: "src/domain/entities/*.ts", role: "entity", classNames: String.raw`[A-Z][A-Za-z0-9]*` },
  { glob: "src/use-cases/dto/*.ts", role: "dto", classNames: String.raw`[A-Z][A-Za-z0-9]*(Request|Response)` },
  { glob: "src/use-cases/ports/*.ts", role: "port", classNames: String.raw`[A-Z][A-Za-z0-9]*` },
  // Pure policies (no IO), named for their role noun. CLOSED allow-list: a new role noun
  // (`Fuser`, `Validator`, `Rules`, …) is added here deliberately, in review — never `\w+`.
  { glob: "src/use-cases/*/policies/*.ts", role: "pure policy", classNames: String.raw`[A-Z][A-Za-z0-9]*Renderer` },
  // Interactors, verb-first `<Verb><Object>`. CLOSED allow-list: a new verb (or `*Coordinator` for
  // a stateful multi-entry interactor) is added here deliberately, in review — never `\w+`.
  { glob: "src/use-cases/*/*.ts", role: "interactor", classNames: String.raw`Create[A-Z][A-Za-z0-9]*` },
  { glob: "src/infrastructure/env.ts", role: "settings", classNames: String.raw`Env` },
  { glob: "src/infrastructure/providers/*/*-provider.ts", role: "provider", classNames: String.raw`[A-Z][A-Za-z0-9]*Provider|FetchLike` },
  { glob: "src/infrastructure/repositories/*/*-repository.ts", role: "repository", classNames: String.raw`[A-Z][A-Za-z0-9]*Repository` },
  { glob: "src/interfaces/http/handlers/*.ts", role: "http handler", classNames: String.raw`([A-Z][A-Za-z0-9]*)?Handler` },
];

/** This project's own Config: the defaults plus its placement manifest. The vitest wrapper uses
 * it; the CLI uses it only when `--root` is this project (a foreign repo gets `defaultConfig()`). */
export function projectConfig(): Config {
  return { ...defaultConfig(), placements: [...PROJECT_PLACEMENTS] };
}

// The repo this file lives in (tests/architecture/ → two levels up).
const OWN_PROJECT_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");

// =====================================================================================
// Finding
// =====================================================================================

export interface Finding {
  ruleId: string;
  name: string;
  path: string; // POSIX-relative to repo root
  line: number;
  what: string;
  fix: string;
  symbol: string; // optional stable token for baseline/exception keys
}

export function makeFinding(
  ruleId: string,
  name: string,
  filePath: string,
  line: number,
  what: string,
  fix: string,
  symbol = "",
): Finding {
  return { ruleId, name, path: filePath, line, what, fix, symbol };
}

/** `RULE-ID path[:symbol]` — the exact baseline-entry / exception-match shape. */
export function findingKey(f: Finding): string {
  return f.symbol ? `${f.ruleId} ${f.path}:${f.symbol}` : `${f.ruleId} ${f.path}`;
}

const BUILTINS = new Set<string>([...builtinModules, ...builtinModules.map((m) => `node:${m}`)]);

function isBuiltin(spec: string): boolean {
  return BUILTINS.has(spec) || BUILTINS.has(spec.replace(/^node:/, ""));
}

function topLevelPackage(spec: string): string {
  if (spec.startsWith("@")) return spec.split("/").slice(0, 2).join("/");
  return spec.split("/")[0] ?? spec;
}

function stem(filePath: string): string {
  return path.basename(filePath).replace(/\.tsx?$/, "");
}

function toPosix(p: string): string {
  return p.split(path.sep).join("/");
}

/**
 * `ts.isImportCall` exists at runtime but is not part of the public `typescript.d.ts` surface,
 * so it is typed here by hand: a dynamic `import(...)` parses as a CallExpression whose
 * `.expression` is the `import` keyword token itself.
 */
function isDynamicImportCall(ts: TSModule, node: import("typescript/ast").CallExpression): boolean {
  return node.expression.kind === ts.SyntaxKind.ImportKeyword;
}

function unwrapParens(ts: TSModule, node: import("typescript/ast").Expression): import("typescript/ast").Expression {
  let current = node;
  while (ts.isParenthesizedExpression(current)) {
    current = current.expression;
  }
  return current;
}

/**
 * `(x as any).prop` — CA-12's cast-and-hedge shape. Written `(expr as any).prop` in source, the
 * cast always sits inside a ParenthesizedExpression, so `left.expression` alone (without
 * unwrapping) never matches an AsExpression directly.
 */
/**
 * Restricts CA-12's `'literal' in x` shape to `x` being a MEMBER access (`this.port`,
 * `someCollaborator.thing`), not a bare identifier. A bare identifier is almost always a plain
 * function parameter or local — idiomatic TS uses `'field' in input` constantly to test whether
 * an optional key was supplied on a partial-update DTO, which is not the CA-12 shape at all (no
 * collaborator, no reflective read of a contract you own). Found auditing `chat-service`
 * (`src/db/annotations-store.ts`: `'flag' in input ? … : …` over a plain update payload).
 */
function isMemberAccessTarget(ts: TSModule, node: import("typescript/ast").Expression): boolean {
  const inner = unwrapParens(ts, node);
  return ts.isPropertyAccessExpression(inner) || ts.isElementAccessExpression(inner);
}

function asAnyPropertyAccess(
  ts: TSModule,
  node: import("typescript/ast").Expression,
  sf: TSSourceFile,
): import("typescript/ast").AsExpression | null {
  if (!ts.isPropertyAccessExpression(node)) return null;
  const inner = unwrapParens(ts, node.expression);
  if (ts.isAsExpression(inner) && inner.type.getText(sf) === "any") return inner;
  return null;
}

// =====================================================================================
// Ctx — parses every hand-written *.ts file under srcRoot once; answers ring classification
// and import-edge questions every check needs. Generated dirs, node_modules, dotfiles excluded.
// =====================================================================================

export interface ImportEdge {
  specifier: string;
  line: number;
  typeOnly: boolean;
  resolvedRing: string | null; // null => external (node builtin or npm package); "__outside_src__"
  resolvedPath: string | null; // absolute path when the specifier resolved to a project file
}

export interface Ctx {
  ts: TSModule;
  repoRoot: string;
  config: Config;
  srcRoot: string;
  files: () => string[];
  sourceFile: (filePath: string) => TSSourceFile;
  relPath: (filePath: string) => string;
  ringOfPath: (filePath: string) => string;
  rank: (ring: string) => number | undefined;
  isSiblingPair: (a: string, b: string) => boolean;
  importEdges: (filePath: string) => ImportEdge[];
  lineOf: (node: TSNode, sf: TSSourceFile) => number;
  /** Top-level packages `ring` may import: its own RP-2 list plus the everywhere list (RP-2
   * global). The one helper every third-party check (CA-02, CA-03, CA-07) goes through. */
  allowedThirdparty: (ring: string) => Set<string>;
}

function loadPathAliases(repoRoot: string, config: Config): Array<[string, string]> {
  const tsconfigFile = path.join(repoRoot, config.tsconfigPath);
  if (!fs.existsSync(tsconfigFile)) return [];
  try {
    const raw = fs.readFileSync(tsconfigFile, "utf8");
    // Minimal JSONC support: strip block and line comments (tsconfig.json commonly has both).
    const stripped = raw
      .replace(/\/\*[\s\S]*?\*\//g, "")
      .replace(/(^|[^:"])\/\/.*$/gm, "$1")
      .replace(/,(\s*[}\]])/g, "$1");
    const json = JSON.parse(stripped) as {
      compilerOptions?: { baseUrl?: string; paths?: Record<string, string[]> };
    };
    const baseUrl = json.compilerOptions?.baseUrl ?? ".";
    const paths = json.compilerOptions?.paths ?? {};
    const out: Array<[string, string]> = [];
    for (const [key, targets] of Object.entries(paths)) {
      const prefix = key.replace(/\/\*$/, "");
      const firstTarget = targets[0] ?? "";
      const target = firstTarget.replace(/\/\*$/, "");
      out.push([prefix, path.resolve(repoRoot, baseUrl, target)]);
    }
    return out;
  } catch {
    return [];
  }
}

export function createCtx(tsMod: TSModule, repoRoot: string, config: Config): Ctx {
  const srcRoot = path.join(repoRoot, config.srcRoot);
  const aliasMap = loadPathAliases(repoRoot, config);
  let filesCache: string[] | null = null;
  const sfCache = new Map<string, TSSourceFile>();

  function listFiles(): string[] {
    if (filesCache) return filesCache;
    const out: string[] = [];
    const walkDir = (dir: string): void => {
      if (!fs.existsSync(dir)) return;
      for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
        if (entry.name === "node_modules" || entry.name.startsWith(".")) continue;
        const full = path.join(dir, entry.name);
        if (entry.isDirectory()) {
          walkDir(full);
        } else if (entry.isFile() && /\.tsx?$/.test(entry.name) && !entry.name.endsWith(".d.ts")) {
          const rel = toPosix(path.relative(srcRoot, full));
          if (config.generatedDirs.some((d) => rel === d || rel.startsWith(d + "/"))) continue;
          out.push(full);
        }
      }
    };
    walkDir(srcRoot);
    out.sort();
    filesCache = out;
    return out;
  }

  function getSourceFile(filePath: string): TSSourceFile {
    let sf = sfCache.get(filePath);
    if (!sf) {
      const text = fs.readFileSync(filePath, "utf8");
      sf = tsMod.createSourceFile(filePath, text, tsMod.ScriptTarget.Latest, true, tsMod.ScriptKind.TS);
      sfCache.set(filePath, sf);
    }
    return sf;
  }

  function relPath(filePath: string): string {
    return toPosix(path.relative(repoRoot, filePath));
  }

  function ringOfPath(filePath: string): string {
    const rel = toPosix(path.relative(srcRoot, filePath));
    const parts = rel.split("/");
    if (parts.length <= 1) {
      return relPath(filePath) === config.entrypoint ? "__entrypoint__" : "__toplevel__";
    }
    const top = parts[0];
    for (const [ringName, cfg] of Object.entries(config.archRings)) {
      if (top === cfg.path.split("/")[0]) return ringName;
    }
    return "__unregistered__";
  }

  function rank(ring: string): number | undefined {
    return config.archRings[ring]?.rank;
  }

  function isSiblingPair(a: string, b: string): boolean {
    if (a === b) return false;
    return config.siblingRings.some((pair) => pair.includes(a) && pair.includes(b));
  }

  function resolveCandidate(base: string): string | null {
    const candidates = [base, `${base}.ts`, `${base}.tsx`, base.replace(/\.js$/, ".ts"), path.join(base, "index.ts")];
    for (const c of candidates) {
      if (fs.existsSync(c) && fs.statSync(c).isFile()) return c;
    }
    return null;
  }

  function resolveSpecifierToPath(fromFile: string, spec: string): string | null {
    if (spec.startsWith(".")) {
      return resolveCandidate(path.resolve(path.dirname(fromFile), spec));
    }
    for (const [prefix, target] of aliasMap) {
      if (spec === prefix || spec.startsWith(`${prefix}/`)) {
        const rest = spec.slice(prefix.length).replace(/^\//, "");
        return resolveCandidate(rest ? path.join(target, rest) : target);
      }
    }
    return null;
  }

  function classifySpecifier(fromFile: string, spec: string): { ring: string | null; resolvedPath: string | null } {
    const resolved = resolveSpecifierToPath(fromFile, spec);
    if (!resolved) return { ring: null, resolvedPath: null };
    if (!resolved.startsWith(srcRoot + path.sep) && resolved !== srcRoot) {
      return { ring: "__outside_src__", resolvedPath: resolved };
    }
    return { ring: ringOfPath(resolved), resolvedPath: resolved };
  }

  function lineOf(node: TSNode, sf: TSSourceFile): number {
    return sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1;
  }

  function allowedThirdparty(ring: string): Set<string> {
    const entries = [...(config.thirdpartyAllow[ring] ?? []), ...config.thirdpartyAllowEverywhere];
    return new Set(entries.map((e) => e.module));
  }

  function importEdges(filePath: string): ImportEdge[] {
    const ts = tsMod;
    const sf = getSourceFile(filePath);
    const edges: ImportEdge[] = [];

    const push = (specifier: string, line: number, typeOnly: boolean): void => {
      const cls = classifySpecifier(filePath, specifier);
      edges.push({ specifier, line, typeOnly, resolvedRing: cls.ring, resolvedPath: cls.resolvedPath });
    };

    const visit = (node: TSNode): void => {
      if (ts.isImportDeclaration(node) && ts.isStringLiteral(node.moduleSpecifier)) {
        push(node.moduleSpecifier.text, lineOf(node, sf), node.importClause?.phaseModifier === ts.SyntaxKind.TypeKeyword);
      } else if (
        ts.isImportEqualsDeclaration(node) &&
        ts.isExternalModuleReference(node.moduleReference) &&
        ts.isStringLiteral(node.moduleReference.expression)
      ) {
        // `import x = require("…")`: an edge like any import; `import type x = require(…)` is type-only.
        push(node.moduleReference.expression.text, lineOf(node, sf), node.isTypeOnly);
      } else if (
        ts.isExportDeclaration(node) &&
        node.moduleSpecifier &&
        ts.isStringLiteral(node.moduleSpecifier)
      ) {
        push(node.moduleSpecifier.text, lineOf(node, sf), node.isTypeOnly === true);
      } else if (
        ts.isCallExpression(node) &&
        ts.isIdentifier(node.expression) &&
        node.expression.text === "require" &&
        node.arguments.length === 1 &&
        node.arguments[0] &&
        ts.isStringLiteral(node.arguments[0])
      ) {
        push(node.arguments[0].text, lineOf(node, sf), false);
      } else if (ts.isCallExpression(node) && isDynamicImportCall(ts, node)) {
        const arg0 = node.arguments[0];
        if (arg0 && ts.isStringLiteral(arg0)) {
          push(arg0.text, lineOf(node, sf), false);
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
    return edges;
  }

  return {
    ts: tsMod,
    repoRoot,
    config,
    srcRoot,
    files: listFiles,
    sourceFile: getSourceFile,
    relPath,
    ringOfPath,
    rank,
    isSiblingPair,
    importEdges,
    lineOf,
    allowedThirdparty,
  };
}

// =====================================================================================
// CA-01 dependency-rule
// =====================================================================================

export function checkCA01(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    const srcRing = ctx.ringOfPath(file);
    if (ctx.rank(srcRing) === undefined) continue;
    for (const edge of ctx.importEdges(file)) {
      if (edge.typeOnly) continue;
      const tgtRing = edge.resolvedRing;
      if (tgtRing === null || tgtRing === "__outside_src__" || ctx.rank(tgtRing) === undefined || tgtRing === srcRing) {
        continue;
      }
      let what: string | null = null;
      if (ctx.isSiblingPair(srcRing, tgtRing)) {
        what = `imports \`${edge.specifier}\` — ${srcRing} and ${tgtRing} are siblings, neither may import the other`;
      } else if ((ctx.rank(tgtRing) as number) > (ctx.rank(srcRing) as number)) {
        what = `imports \`${edge.specifier}\` — ${srcRing} (ring ${ctx.rank(srcRing)}) may not import outer ring ${tgtRing} (ring ${ctx.rank(tgtRing)})`;
      }
      if (what) {
        findings.push(
          makeFinding(
            "CA-01",
            "dependency-rule",
            ctx.relPath(file),
            edge.line,
            what,
            "declare a port in use-cases/ports/ from the call site's needs, implement it in " +
              "infrastructure/repositories/, inject it (CA-04/CA-05)",
            stem(file),
          ),
        );
      }
    }
  }
  return findings;
}

// =====================================================================================
// CA-02 framework-free-core
// =====================================================================================

export function checkCA02(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    const ring = ctx.ringOfPath(file);
    if (ring !== "domain" && ring !== "use-cases") continue;
    const allow = ctx.allowedThirdparty(ring);
    for (const edge of ctx.importEdges(file)) {
      // Type-only imports count: a driver type in a port signature (a transaction session)
      // couples the core to the driver without any runtime edge (CA-27).
      if (edge.resolvedRing !== null) continue;
      if (isBuiltin(edge.specifier)) continue;
      const top = topLevelPackage(edge.specifier);
      if (allow.has(top)) continue;
      findings.push(
        makeFinding(
          "CA-02",
          "framework-free-core",
          ctx.relPath(file),
          edge.line,
          `${ring} imports third-party \`${top}\``,
          `translate at the adapter, or add \`${top}\` to the ${ring} allow-list with a reason (RP-2)`,
          stem(file),
        ),
      );
    }
  }
  return findings;
}

// =====================================================================================
// CA-03 utils-at-the-bottom
// =====================================================================================

export function checkCA03(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  // Everywhere-allowed libraries (RP-2 global) merge in here too — NOT the per-ring `utils`
  // list (which stays empty by default): utils is otherwise stdlib-only.
  const allow = new Set(ctx.config.thirdpartyAllowEverywhere.map((e) => e.module));
  for (const file of ctx.files()) {
    if (ctx.ringOfPath(file) !== "utils") continue;
    for (const edge of ctx.importEdges(file)) {
      if (edge.typeOnly) continue;
      if (edge.resolvedRing === null && isBuiltin(edge.specifier)) continue;
      if (edge.resolvedRing === null && allow.has(topLevelPackage(edge.specifier))) continue;
      findings.push(
        makeFinding(
          "CA-03",
          "utils-at-the-bottom",
          ctx.relPath(file),
          edge.line,
          `utils imports \`${edge.specifier}\``,
          "move this helper's dependency out, or move the helper out of utils/ if it needs a project type",
          stem(file),
        ),
      );
    }
  }
  return findings;
}

// =====================================================================================
// CA-04 ports-owned-inward (mechanical subset: use-cases never imports infrastructure directly)
// =====================================================================================

export function checkCA04(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    if (ctx.ringOfPath(file) !== "use-cases") continue;
    for (const edge of ctx.importEdges(file)) {
      if (edge.typeOnly) continue;
      if (edge.resolvedRing === "infrastructure") {
        findings.push(
          makeFinding(
            "CA-04",
            "ports-owned-inward",
            ctx.relPath(file),
            edge.line,
            `use-cases imports infrastructure module \`${edge.specifier}\` directly`,
            "declare/extend a port in use-cases/ports/ and depend on that instead",
            stem(file),
          ),
        );
      }
    }
  }
  return findings;
}

// =====================================================================================
// CA-05 constructor-injection
//
// TS idiom: a named immutable record is a `readonly` interface/type (never a class), so CA-05
// only ever scans ClassDeclaration nodes — a class is either a component with real collaborators
// (needs a constructor) or one of: (a) it extends Error (a custom domain error), or (b) it holds
// no state at all (zero PropertyDeclaration members — a stateless policy/Null Object with only
// methods and/or constants). Anything else with no constructor is the finding.
// =====================================================================================

function classExtendsErrorLike(ts: TSModule, cls: import("typescript/ast").ClassDeclaration, sf: TSSourceFile): boolean {
  const heritage = cls.heritageClauses?.find((h) => h.token === ts.SyntaxKind.ExtendsKeyword);
  if (!heritage) return false;
  return heritage.types.some((t) => {
    const name = (ts.isExpressionWithTypeArguments(t) ? t.expression : t).getText(sf);
    return name === "Error" || name.endsWith("Error");
  });
}

function hasConstructor(ts: TSModule, cls: import("typescript/ast").ClassDeclaration): boolean {
  return cls.members.some((m) => ts.isConstructorDeclaration(m));
}

function hasStateField(ts: TSModule, cls: import("typescript/ast").ClassDeclaration): boolean {
  // STATIC properties are class-level constants, not per-instance collaborator state — a
  // zero-field Null Object may still declare `static readonly SOME_LABEL = "…"` beside its
  // methods without that alone requiring a constructor.
  return cls.members.some(
    (m) => ts.isPropertyDeclaration(m) && !(m.modifiers ?? []).some((mod) => mod.kind === ts.SyntaxKind.StaticKeyword),
  );
}

export function checkCA05(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isClassDeclaration(node) && node.name) {
        if (
          !hasConstructor(ts, node) &&
          hasStateField(ts, node) &&
          !classExtendsErrorLike(ts, node, sf)
        ) {
          findings.push(
            makeFinding(
              "CA-05",
              "constructor-injection",
              ctx.relPath(file),
              ctx.lineOf(node, sf),
              `class \`${node.name.getText(sf)}\` holds state fields but has no constructor`,
              "add every collaborator as a constructor parameter, or drop the fields (make it a " +
                "stateless class or a readonly interface/type instead)",
              node.name.getText(sf),
            ),
          );
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return findings;
}

// =====================================================================================
// CA-06 no-free-functions
//
// TS form: a top-level `function` declaration OR a top-level `const x = (...) => ...` /
// `const x = function (...) {...}` fails outside utils/ and the entrypoint. An exported `const`
// of a NON-function value (a constant, a config object) is fine — only function-shaped
// top-level bindings are in scope.
// =====================================================================================

export function checkCA06(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    const ring = ctx.ringOfPath(file);
    if (ring === "utils") continue;
    const isEntrypoint = ctx.relPath(file) === ctx.config.entrypoint;
    const sf = ctx.sourceFile(file);
    for (const stmt of sf.statements) {
      if (ts.isFunctionDeclaration(stmt) && stmt.name) {
        if (isEntrypoint && stmt.name.text === ctx.config.entrypointFunction) continue;
        findings.push(
          makeFinding(
            "CA-06",
            "no-free-functions",
            ctx.relPath(file),
            ctx.lineOf(stmt, sf),
            `top-level function \`${stmt.name.text}\``,
            "fold into the owning class as a method, or move pure logic to utils/<category>",
            stmt.name.text,
          ),
        );
      } else if (ts.isVariableStatement(stmt)) {
        for (const decl of stmt.declarationList.declarations) {
          if (!ts.isIdentifier(decl.name) || !decl.initializer) continue;
          const isFnValue = ts.isArrowFunction(decl.initializer) || ts.isFunctionExpression(decl.initializer);
          if (!isFnValue) continue;
          if (isEntrypoint && decl.name.text === ctx.config.entrypointFunction) continue;
          findings.push(
            makeFinding(
              "CA-06",
              "no-free-functions",
              ctx.relPath(file),
              ctx.lineOf(stmt, sf),
              `top-level function-valued const \`${decl.name.text}\``,
              "fold into the owning class as a method, or move pure logic to utils/<category>",
              decl.name.text,
            ),
          );
        }
      }
    }
  }
  return findings;
}

// =====================================================================================
// CA-07 providers-and-repositories
// =====================================================================================

/** The store sub-dir `<a>` of a srcRoot-relative path under `<repositoriesDir>/<a>/`, or null for a
 * path outside repositoriesDir or a file at its root (root files belong to no store). */
function repositoryStoreDir(rel: string, repositoriesPrefix: string): string | null {
  if (!rel.startsWith(repositoriesPrefix)) return null;
  const parts = rel.slice(repositoriesPrefix.length).split("/");
  return parts.length >= 2 ? (parts[0] ?? null) : null;
}

export function checkCA07(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  const providersPrefix = `${ctx.config.providersDir}/`;
  const repositoriesPrefix = `${ctx.config.repositoriesDir}/`;
  const allowRepo = ctx.allowedThirdparty("infrastructure.repositories");

  for (const file of ctx.files()) {
    const rel = toPosix(path.relative(ctx.srcRoot, file));
    if (rel.startsWith(providersPrefix)) {
      for (const edge of ctx.importEdges(file)) {
        if (edge.typeOnly || !edge.resolvedPath) continue;
        const targetRel = toPosix(path.relative(ctx.srcRoot, edge.resolvedPath));
        if (targetRel.startsWith(repositoriesPrefix)) {
          findings.push(
            makeFinding(
              "CA-07",
              "providers-and-repositories",
              ctx.relPath(file),
              edge.line,
              `a provider imports a repository (\`${edge.specifier}\`)`,
              "repositories sit on providers, never the reverse — invert the dependency",
              stem(file),
            ),
          );
        }
      }
    } else if (rel.startsWith(repositoriesPrefix)) {
      const ownStore = repositoryStoreDir(rel, repositoriesPrefix);
      for (const edge of ctx.importEdges(file)) {
        const targetStore = edge.resolvedPath
          ? repositoryStoreDir(toPosix(path.relative(ctx.srcRoot, edge.resolvedPath)), repositoriesPrefix)
          : null;
        if (ownStore !== null && targetStore !== null && targetStore !== ownStore) {
          findings.push(
            makeFinding(
              "CA-07",
              "providers-and-repositories",
              ctx.relPath(file),
              edge.line,
              `repository \`${ownStore}\` imports sibling repository \`${targetStore}\``,
              "needing another store's capability → a narrow interface owned by the consumer, satisfied " +
                "structurally by the concrete repository, wired in bootstrap",
              stem(file),
            ),
          );
        }
        if (edge.typeOnly || edge.resolvedRing !== null) continue;
        if (isBuiltin(edge.specifier)) continue;
        const top = topLevelPackage(edge.specifier);
        if (allowRepo.has(top)) continue;
        findings.push(
          makeFinding(
            "CA-07",
            "providers-and-repositories",
            ctx.relPath(file),
            edge.line,
            `repository imports third-party \`${top}\` directly`,
            `move \`${top}\` behind a provider, or add it to the repositories allow-list (RP-2)`,
            stem(file),
          ),
        );
      }
    }
  }

  const allowInterfaces = ctx.allowedThirdparty("interfaces");
  for (const file of ctx.files()) {
    if (ctx.ringOfPath(file) !== "interfaces") continue;
    for (const edge of ctx.importEdges(file)) {
      if (edge.typeOnly || edge.resolvedRing !== null) continue;
      if (isBuiltin(edge.specifier)) continue;
      const top = topLevelPackage(edge.specifier);
      if (allowInterfaces.has(top)) continue;
      findings.push(
        makeFinding(
          "CA-07",
          "providers-and-repositories",
          ctx.relPath(file),
          edge.line,
          `interfaces imports third-party \`${top}\` directly`,
          "add it to the interfaces allow-list with a reason (RP-2), or move it behind a port",
          stem(file),
        ),
      );
    }
  }
  return findings;
}

// =====================================================================================
// CA-08 config-as-values
// =====================================================================================

export function checkCA08(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  const settingsFile = path.resolve(ctx.repoRoot, ctx.config.settingsFile);
  for (const file of ctx.files()) {
    if (path.resolve(file) === settingsFile) continue;
    const ring = ctx.ringOfPath(file);
    const rel = toPosix(path.relative(ctx.srcRoot, file));
    const allowed =
      ring === "__entrypoint__" ||
      ctx.config.settingsAllowedRings.includes(ring) ||
      (ring === "infrastructure" && rel.startsWith(`${ctx.config.providersDir}/`));
    if (allowed) continue;
    for (const edge of ctx.importEdges(file)) {
      if (edge.typeOnly || !edge.resolvedPath) continue;
      if (path.resolve(edge.resolvedPath) === settingsFile) {
        findings.push(
          makeFinding(
            "CA-08",
            "config-as-values",
            ctx.relPath(file),
            edge.line,
            `imports the settings module \`${edge.specifier}\` outside providers/bootstrap/main`,
            "pass an immutable config record from use-cases/config instead",
            stem(file),
          ),
        );
      }
    }
  }
  return findings;
}

// =====================================================================================
// CA-09 no-service-locator
//
// TS spellings: `fastify.decorate`, `app.locals`, `request.server.<x>`, global singletons
// (`globalThis.x = …`), and a module-level MUTABLE `let`/`var` (grep + one AST pass — a top-level
// `let` is the TS shape of a module-global cache/singleton the constructor-DI rule exists to ban).
// =====================================================================================

export function checkCA09(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const patterns = ctx.config.serviceLocatorPatterns.map((p) => new RegExp(p));
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    const text = fs.readFileSync(file, "utf8");
    text.split("\n").forEach((line, idx) => {
      for (const pattern of patterns) {
        if (pattern.test(line)) {
          findings.push(
            makeFinding(
              "CA-09",
              "no-service-locator",
              ctx.relPath(file),
              idx + 1,
              `service-locator shape: ${line.trim()}`,
              "build the component with its collaborators through the constructor instead",
              stem(file),
            ),
          );
        }
      }
    });

    const sf = ctx.sourceFile(file);
    for (const stmt of sf.statements) {
      if (!ts.isVariableStatement(stmt)) continue;
      const isConst = (stmt.declarationList.flags & ts.NodeFlags.Const) !== 0;
      if (isConst) continue;
      for (const decl of stmt.declarationList.declarations) {
        if (!ts.isIdentifier(decl.name)) continue;
        findings.push(
          makeFinding(
            "CA-09",
            "no-service-locator",
            ctx.relPath(file),
            ctx.lineOf(stmt, sf),
            `module-level mutable \`${decl.name.text}\` (let/var at top level)`,
            "make it a constructor-injected collaborator instead of a module-global cache",
            decl.name.text,
          ),
        );
      }
    }
  }
  return findings;
}

// =====================================================================================
// CA-10 fail-loud-boot
//
// TS spelling: `try { require(...) }` / `try { await import(...) }` guarded by a `catch` —
// staged-delivery import guards, banned same as Python's `except ImportError`.
// =====================================================================================

export function checkCA10(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isTryStatement(node) && node.catchClause) {
        let hit: TSNode | null = null;
        const scan = (n: TSNode): void => {
          if (hit) return;
          if (ts.isCallExpression(n)) {
            if (ts.isIdentifier(n.expression) && n.expression.text === "require") {
              hit = n;
              return;
            }
            if (isDynamicImportCall(ts, n)) {
              hit = n;
              return;
            }
          }
          ts.forEachChild(n, scan);
        };
        scan(node.tryBlock);
        if (hit) {
          const line = ctx.lineOf(hit, sf);
          findings.push(
            makeFinding(
              "CA-10",
              "fail-loud-boot",
              ctx.relPath(file),
              line,
              sf.text.split("\n")[line - 1]?.trim() ?? "",
              "delete the guard in the same change that lands the module",
              stem(file),
            ),
          );
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return findings;
}

// =====================================================================================
// CA-11 named-port-shapes
// =====================================================================================

function containsTupleType(ts: TSModule, node: import("typescript/ast").TypeNode): boolean {
  let found = false;
  const visit = (n: TSNode): void => {
    if (found) return;
    if (ts.isTupleTypeNode(n)) {
      found = true;
      return;
    }
    ts.forEachChild(n, visit);
  };
  visit(node);
  return found;
}

export function checkCA11(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];
  const portsDirAbs = path.join(ctx.srcRoot, ctx.config.portsDir);
  if (!fs.existsSync(portsDirAbs)) return findings;
  const portsPrefix = `${ctx.config.portsDir}/`;
  for (const file of ctx.files()) {
    if (!toPosix(path.relative(ctx.srcRoot, file)).startsWith(portsPrefix)) continue;
    const sf = ctx.sourceFile(file);
    for (const stmt of sf.statements) {
      if (!ts.isInterfaceDeclaration(stmt)) continue;
      const ifaceName = stmt.name.getText(sf);
      for (const member of stmt.members) {
        if (!ts.isMethodSignature(member)) continue;
        const memberName = member.name.getText(sf);
        const typesToCheck = [member.type, ...member.parameters.map((p) => p.type)].filter(
          (t): t is import("typescript/ast").TypeNode => t !== undefined,
        );
        if (typesToCheck.some((t) => containsTupleType(ts, t))) {
          findings.push(
            makeFinding(
              "CA-11",
              "named-port-shapes",
              ctx.relPath(file),
              ctx.lineOf(member, sf),
              `${ifaceName}.${memberName} takes or returns a bare tuple`,
              "name the shape as a readonly interface/type beside the port",
              `${ifaceName}.${memberName}`,
            ),
          );
        }
      }
    }
  }
  return findings;
}

// =====================================================================================
// CA-12 read-ports-directly
//
// Detected shapes (documented limits: no TypeChecker is used, so these are STRUCTURAL matches,
// not type-verified — a false positive is possible if `as any` or the `in` check targets
// something that is legitimately not a port):
//   - `(x as any).prop ?? default`         — cast-and-hedge on an owned contract
//   - `'literal' in x ? a : b`             — reflective membership probe with a literal key
// Optional-chaining-with-fallback on a port-typed collaborator (`this.port?.prop ?? default`) is
// NOT checked here: telling "port-typed" apart from "any nullable field" needs the TypeChecker
// (a full `ts.Program`, not per-file `createSourceFile`), which this script deliberately avoids
// to stay a single-dependency, no-build audit tool. See lang/typescript.md for the tradeoff.
// =====================================================================================

export function checkCA12(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    if (!ctx.config.contractOwningRings.includes(ctx.ringOfPath(file))) continue;
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken) {
        const left = node.left;
        const asAny = asAnyPropertyAccess(ts, left, sf);
        if (asAny) {
          findings.push(
            makeFinding(
              "CA-12",
              "read-ports-directly",
              ctx.relPath(file),
              ctx.lineOf(node, sf),
              `(${asAny.expression.getText(sf)} as any).${(left as import("typescript/ast").PropertyAccessExpression).name.getText(sf)} ?? …`,
              "declare the member on the port and read it directly",
              stem(file),
            ),
          );
        }
      }
      if (
        ts.isConditionalExpression(node) &&
        ts.isBinaryExpression(node.condition) &&
        node.condition.operatorToken.kind === ts.SyntaxKind.InKeyword &&
        ts.isStringLiteralLike(node.condition.left) &&
        isMemberAccessTarget(ts, node.condition.right)
      ) {
        findings.push(
          makeFinding(
            "CA-12",
            "read-ports-directly",
            ctx.relPath(file),
            ctx.lineOf(node, sf),
            `'${node.condition.left.text}' in ${node.condition.right.getText(sf)} ? … : …`,
            "declare the member on the port and read it directly",
            stem(file),
          ),
        );
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return findings;
}

// =====================================================================================
// CA-13 null-object-not-null
// =====================================================================================

function isNullableTypeNode(ts: TSModule, typeNode: import("typescript/ast").TypeNode): boolean {
  if (ts.isUnionTypeNode(typeNode)) {
    return typeNode.types.some(
      (t) =>
        t.kind === ts.SyntaxKind.UndefinedKeyword ||
        t.kind === ts.SyntaxKind.NullKeyword ||
        (ts.isLiteralTypeNode(t) && t.literal.kind === ts.SyntaxKind.NullKeyword),
    );
  }
  return false;
}

export function checkCA13(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    if (!ctx.config.nullableCollaboratorRings.includes(ctx.ringOfPath(file))) continue;
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isClassDeclaration(node)) {
        const clsName = node.name?.getText(sf) ?? "(anonymous)";
        for (const member of node.members) {
          if (!ts.isConstructorDeclaration(member)) continue;
          for (const param of member.parameters) {
            const optional = param.questionToken !== undefined;
            const nullableUnion = param.type ? isNullableTypeNode(ts, param.type) : false;
            if (optional || nullableUnion) {
              const paramName = param.name.getText(sf);
              const typeText = param.type?.getText(sf) ?? "";
              findings.push(
                makeFinding(
                  "CA-13",
                  "null-object-not-null",
                  ctx.relPath(file),
                  ctx.lineOf(member, sf),
                  `${clsName}.constructor(${paramName}${optional ? "?" : ""}: ${typeText})`,
                  "ship a Null Object beside the port; read the switch once in the composition root",
                  `${clsName}.constructor`,
                ),
              );
            }
          }
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return findings;
}

// =====================================================================================
// CA-14 probe-through-ports
// =====================================================================================

function portDeclaredNamesForFile(ts: TSModule, sf: TSSourceFile): Set<string> {
  const names = new Set<string>();
  for (const stmt of sf.statements) {
    if (!ts.isInterfaceDeclaration(stmt)) continue;
    for (const member of stmt.members) {
      if ((ts.isMethodSignature(member) || ts.isPropertySignature(member)) && member.name) {
        names.add(member.name.getText(sf));
      }
    }
  }
  return names;
}

function providerWorkMethods(ctx: Ctx): Set<string> {
  const ts = ctx.ts;
  const providersPrefix = `${ctx.config.providersDir}/`;
  const providers = new Set<string>();
  for (const file of ctx.files()) {
    if (!toPosix(path.relative(ctx.srcRoot, file)).startsWith(providersPrefix)) continue;
    const sf = ctx.sourceFile(file);
    for (const stmt of sf.statements) {
      if (!ts.isClassDeclaration(stmt) || !stmt.name?.getText(sf).endsWith("Provider")) continue;
      for (const member of stmt.members) {
        if (!ts.isMethodDeclaration(member) || !member.name) continue;
        const name = member.name.getText(sf);
        const isPrivate =
          member.modifiers?.some((m) => m.kind === ts.SyntaxKind.PrivateKeyword) || name.startsWith("_");
        if (!isPrivate) providers.add(name);
      }
    }
  }

  const portsPrefix = `${ctx.config.portsDir}/`;
  const ports = new Set<string>();
  for (const file of ctx.files()) {
    if (!toPosix(path.relative(ctx.srcRoot, file)).startsWith(portsPrefix)) continue;
    for (const n of portDeclaredNamesForFile(ts, ctx.sourceFile(file))) ports.add(n);
  }

  for (const n of ports) providers.delete(n);
  for (const n of ctx.config.lifecycleMethods) providers.delete(n);
  return providers;
}

export function checkCA14(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const guarded = providerWorkMethods(ctx);
  if (guarded.size === 0) return [];
  const bootstrapPrefix = `${ctx.config.bootstrapDir}/`;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    if (!toPosix(path.relative(ctx.srcRoot, file)).startsWith(bootstrapPrefix)) continue;
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isCallExpression(node) && ts.isPropertyAccessExpression(node.expression)) {
        const name = node.expression.name.getText(sf);
        if (guarded.has(name)) {
          findings.push(
            makeFinding(
              "CA-14",
              "probe-through-ports",
              ctx.relPath(file),
              ctx.lineOf(node, sf),
              `.${name}() called past its port`,
              "ask the port the use cases ask, or add the question to it",
              `${stem(file)}.${name}`,
            ),
          );
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return findings;
}

// =====================================================================================
// CA-15 composition-root-wires
// =====================================================================================

function isAsyncFunctionLike(ts: TSModule, node: TSNode): node is
  | import("typescript/ast").FunctionDeclaration
  | import("typescript/ast").FunctionExpression
  | import("typescript/ast").ArrowFunction
  | import("typescript/ast").MethodDeclaration {
  const isFnShape =
    ts.isFunctionDeclaration(node) ||
    ts.isFunctionExpression(node) ||
    ts.isArrowFunction(node) ||
    ts.isMethodDeclaration(node);
  if (!isFnShape) return false;
  return (node.modifiers ?? []).some((m) => m.kind === ts.SyntaxKind.AsyncKeyword);
}

/** CA-15 `await`/`async` findings in one wiring file; `fix` and `symbol` go on each finding. */
function wiringFileFindings(ctx: Ctx, file: string, fix: string, symbol: string): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];
  const sf = ctx.sourceFile(file);
  const lines = sf.text.split("\n");
  const visit = (node: TSNode): void => {
    const isAwait = node.kind === ts.SyntaxKind.AwaitExpression;
    const isAsyncFn = isAsyncFunctionLike(ts, node);
    if (isAwait || isAsyncFn) {
      const line = ctx.lineOf(node, sf);
      findings.push(
        makeFinding("CA-15", "composition-root-wires", ctx.relPath(file), line, lines[line - 1]?.trim() ?? "", fix, symbol),
      );
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return findings;
}

export function checkCA15(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  let findings: Finding[] = [];
  const wiringPath = path.join(ctx.repoRoot, ctx.config.wiringModule);
  if (fs.existsSync(wiringPath)) {
    findings = findings.concat(
      wiringFileFindings(ctx, wiringPath, "move the await to Container.start(); wire() constructs only", "wire"),
    );
  }
  const factoriesPrefix = `${ctx.config.factoriesDir}/`;
  for (const file of ctx.files()) {
    if (!toPosix(path.relative(ctx.srcRoot, file)).startsWith(factoriesPrefix)) continue;
    findings = findings.concat(
      wiringFileFindings(
        ctx,
        file,
        "a factory constructs only: move the await into an interactor (orchestration) or Container.start() (lifecycle)",
        stem(file),
      ),
    );
  }

  if (ctx.config.remoteCompileNames.length > 0) {
    const bootstrapPrefix = `${ctx.config.bootstrapDir}/`;
    for (const file of ctx.files()) {
      if (!toPosix(path.relative(ctx.srcRoot, file)).startsWith(bootstrapPrefix)) continue;
      const sf = ctx.sourceFile(file);
      const visit = (node: TSNode): void => {
        if (ts.isCallExpression(node) && ts.isPropertyAccessExpression(node.expression)) {
          const name = node.expression.name.getText(sf);
          if (ctx.config.remoteCompileNames.includes(name)) {
            findings.push(
              makeFinding(
                "CA-15",
                "composition-root-wires",
                ctx.relPath(file),
                ctx.lineOf(node, sf),
                `${node.expression.getText(sf)}(...) compiles a remote document during wiring`,
                "put it behind a port that can be asked again (with a TTL)",
                stem(file),
              ),
            );
          }
        }
        ts.forEachChild(node, visit);
      };
      visit(sf);
    }
  }
  return findings;
}

// =====================================================================================
// CA-16 handlers-take-interactors
// =====================================================================================

export function checkCA16(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    if (ctx.ringOfPath(file) !== "interfaces") continue;
    for (const edge of ctx.importEdges(file)) {
      if (edge.typeOnly || !edge.resolvedPath) continue;
      const rel = toPosix(path.relative(ctx.srcRoot, edge.resolvedPath));
      const forbidden = ctx.config.forbiddenFromInterfaces.some((f) => rel === f || rel.startsWith(`${f}/`));
      if (forbidden) {
        findings.push(
          makeFinding(
            "CA-16",
            "handlers-take-interactors",
            ctx.relPath(file),
            edge.line,
            `interfaces imports \`${edge.specifier}\` directly`,
            "depend on the interactor; add the missing use case if the port answer isn't there yet",
            stem(file),
          ),
        );
      }
    }
  }
  return findings;
}

// =====================================================================================
// CA-17 triggers-outside-use-cases
//
// Triggers (timers, schedulers, polling loops, queue consumers) are driving adapters: they live in
// `interfaces/<trigger>/` (e.g. `interfaces/scheduling/`) as a `<Thing>Timer`/`<Thing>Consumer`
// that calls the interactor inward — never in a use case, and never in `infrastructure/` (CA-22).
//
// D correction: the first version exempted an infinite-form loop that had its OWN `break`
// (`_OwnBreakFinder`'s TS twin) — that let a daemon that breaks on a stop flag through unflagged.
// The shape that actually matters is whether the loop WAITS ON THE CLOCK OR THE WORLD: `await`, or
// a call to `setTimeout`/a callee named `sleep`/`delay`. A `break`/`return` inside no longer
// exempts a waiting loop. A synchronous infinite-form loop with no wait (a greedy match/scan loop,
// `break` or not) stays legal — it is a parse loop, not a trigger. `bodyWaits` does not descend into
// nested function/lambda/closure bodies (a wait inside a callback passed to the loop is not the
// LOOP waiting), but DOES descend into nested loops — those still run on the same synchronous
// control flow as the outer one.
// =====================================================================================

const WAIT_CALL_NAMES = new Set(["setTimeout", "sleep", "delay"]);

function calleeName(ts: TSModule, node: import("typescript/ast").CallExpression, sf: TSSourceFile): string | null {
  const expr = node.expression;
  if (ts.isIdentifier(expr)) return expr.text;
  if (ts.isPropertyAccessExpression(expr)) return expr.name.getText(sf);
  return null;
}

function bodyWaits(ts: TSModule, body: TSNode, sf: TSSourceFile): boolean {
  let found = false;
  const functionKinds = new Set([
    ts.SyntaxKind.FunctionDeclaration,
    ts.SyntaxKind.FunctionExpression,
    ts.SyntaxKind.ArrowFunction,
    ts.SyntaxKind.MethodDeclaration,
    ts.SyntaxKind.GetAccessor,
    ts.SyntaxKind.SetAccessor,
  ]);
  const visit = (n: TSNode): void => {
    if (found) return;
    if (n.kind === ts.SyntaxKind.AwaitExpression || (ts.isForOfStatement(n) && n.awaitModifier)) {
      found = true; // `for await (...)` waits on the stream without an AwaitExpression node
      return;
    }
    if (ts.isCallExpression(n)) {
      const name = calleeName(ts, n, sf);
      if (name && WAIT_CALL_NAMES.has(name)) {
        found = true;
        return;
      }
    }
    // Do not descend into a nested function/lambda/closure body — a wait INSIDE a callback the
    // loop merely passes along is not the loop itself waiting. Nested loops are NOT a boundary:
    // they share the outer loop's own synchronous control flow.
    if (functionKinds.has(n.kind)) return;
    ts.forEachChild(n, visit);
  };
  visit(body);
  return found;
}

function isUnboundedLoop(ts: TSModule, node: TSNode, sf: TSSourceFile): boolean {
  if (ts.isWhileStatement(node)) {
    if (node.expression.kind !== ts.SyntaxKind.TrueKeyword) return false;
    return bodyWaits(ts, node.statement, sf);
  }
  if (ts.isForStatement(node)) {
    if (node.initializer || node.condition || node.incrementor) return false;
    return bodyWaits(ts, node.statement, sf);
  }
  return false;
}

export function checkCA17(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    if (ctx.ringOfPath(file) !== "use-cases") continue;
    const sf = ctx.sourceFile(file);
    const lines = sf.text.split("\n");
    const visit = (node: TSNode): void => {
      if ((ts.isWhileStatement(node) || ts.isForStatement(node)) && isUnboundedLoop(ts, node, sf)) {
        const line = ctx.lineOf(node, sf);
        findings.push(
          makeFinding(
            "CA-17",
            "triggers-outside-use-cases",
            ctx.relPath(file),
            line,
            lines[line - 1]?.trim() ?? "",
            "move the loop to a *Timer in interfaces/scheduling/ that calls the interactor inward",
            stem(file),
          ),
        );
      }
      if (ts.isCallExpression(node) && ts.isIdentifier(node.expression) && node.expression.text === "setInterval") {
        const line = ctx.lineOf(node, sf);
        findings.push(
          makeFinding(
            "CA-17",
            "triggers-outside-use-cases",
            ctx.relPath(file),
            line,
            lines[line - 1]?.trim() ?? "",
            "move the timer to a *Timer in interfaces/scheduling/ that calls the interactor inward",
            stem(file),
          ),
        );
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return findings;
}

// =====================================================================================
// CA-18 queries-outside-code (recommended — only when the project has opted in with a queries dir)
// =====================================================================================

function looksLikeSql(value: string, pattern: RegExp): boolean {
  const stripped = value.replace(/^\s+/, "");
  const match = pattern.exec(stripped);
  if (!match || match.index !== 0) return false;
  return stripped.split(/\s+/).filter(Boolean).length > 1;
}

// The hand-written files CA-18 judges: every file of a folder in which some file imports a
// library that runs SQL text (`Config.sqlDriverImports`) or a file under a generated dir
// (generated queries hand out an executor that takes SQL text). The whole folder counts because
// a file calls the methods of a handle built next door without importing the handle's library.
// A type-only import counts: a file that names a connection type can be handed one. A statement
// kept in a folder that imports neither and handed to another folder's method that takes SQL
// text is not seen.
function filesThatCanRunSql(ctx: Ctx): string[] {
  const drivers = ctx.config.sqlDriverImports;
  const generated = ctx.config.generatedDirs.map((d) => d.replace(/^\/+|\/+$/g, ""));
  const canRunSql = (edge: ImportEdge): boolean => {
    if (drivers.some((d) => edge.specifier === d || edge.specifier.startsWith(`${d}/`))) return true;
    if (!edge.resolvedPath) return false;
    const target = toPosix(path.relative(ctx.srcRoot, edge.resolvedPath));
    return generated.some((g) => target.startsWith(`${g}/`));
  };
  const reaches = new Set<string>();
  for (const file of ctx.files()) {
    if (ctx.importEdges(file).some(canRunSql)) reaches.add(path.dirname(file));
  }
  return ctx.files().filter((file) => reaches.has(path.dirname(file)));
}

export function checkCA18(ctx: Ctx): Finding[] | null {
  if (!ctx.config.queriesDir) return null;
  const ts = ctx.ts;
  const pattern = new RegExp(ctx.config.sqlKeywordPattern, "i");
  const queriesPrefix = `${ctx.config.queriesDir.replace(/\/$/, "")}/`;
  const findings: Finding[] = [];
  for (const file of filesThatCanRunSql(ctx)) {
    const rel = toPosix(path.relative(ctx.srcRoot, file));
    if (rel.startsWith(queriesPrefix)) continue;
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isStringLiteralLike(node) && looksLikeSql(node.text, pattern)) {
        findings.push(
          makeFinding(
            "CA-18",
            "queries-outside-code",
            ctx.relPath(file),
            ctx.lineOf(node, sf),
            "SQL keyword in a string literal",
            `move the statement into ${ctx.config.queriesDir} and call the generated method`,
            stem(file),
          ),
        );
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return findings;
}

// =====================================================================================
// CA-21 adapters-take-data-not-policy
//
// D: the infrastructure ring (providers/, repositories/, and anything else in it) may import from
// the use-cases ring only its contract: `ports/`, `dto/`, `errors`, `config` (direct imports). An adapter that
// imports an interactor or a policy module (e.g. a feature folder under `use-cases/<feature>/`)
// decides WHAT to ask its backend, which is the interactor's job — the interactor computes the
// inputs and passes them through the port as data. No exemption: triggers that call an interactor
// inward live in `interfaces/<trigger>/` (CA-17), and CA-22 keeps every other loose module out of
// `infrastructure/`, so the whole ring is in scope.
// =====================================================================================

const CA21_ALLOWED_USE_CASES_MODULES = new Set(["ports", "dto", "errors", "config"]);

function isAllowedUseCasesImport(ctx: Ctx, targetRel: string): boolean {
  const useCasesTop = ctx.config.archRings["use-cases"]?.path.split("/")[0] ?? "use-cases";
  const prefix = `${useCasesTop}/`;
  if (!targetRel.startsWith(prefix)) return false;
  const rest = targetRel.slice(prefix.length);
  const firstSegment = (rest.split("/")[0] ?? "").replace(/\.tsx?$/, "");
  return CA21_ALLOWED_USE_CASES_MODULES.has(firstSegment);
}

export function checkCA21(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    if (ctx.ringOfPath(file) !== "infrastructure") continue;
    for (const edge of ctx.importEdges(file)) {
      if (edge.typeOnly || edge.resolvedRing !== "use-cases" || !edge.resolvedPath) continue;
      const targetRel = toPosix(path.relative(ctx.srcRoot, edge.resolvedPath));
      if (isAllowedUseCasesImport(ctx, targetRel)) continue;
      findings.push(
        makeFinding(
          "CA-21",
          "adapters-take-data-not-policy",
          ctx.relPath(file),
          edge.line,
          `adapter imports use-cases module \`${edge.specifier}\` directly (only ports/dto/errors/config are allowed)`,
          "pass the computed inputs as a named record through the port; the interactor decides WHAT",
          stem(file),
        ),
      );
    }
  }
  return findings;
}

// =====================================================================================
// CA-22 infrastructure-holds-only-adapters
//
// D: every hand-written file in the infrastructure ring sits under `providersDir`,
// `repositoriesDir`, a `generatedDirs` or `mechanismDirs` entry, or IS `settingsFile`. A loose module anywhere else in
// `infrastructure/` sits outside every import contract (CA-07, CA-21 key off those sub-dirs) — in
// chat-v2 three hid there, one explicitly to dodge "providers may not import repositories" (fix:
// an adapter needing another store's capability → a narrow interface owned by the consumer,
// satisfied structurally by the concrete repository, wired in bootstrap — never an import of it).
// Triggers that call a use case belong in `interfaces/<trigger>/` (CA-17), not here.
// The `mechanismDirs` widening carries its own tripwires (`mechanismFindings`): each entry must be a
// sub-dir of infrastructure/ disjoint from the other sub-dir contracts; a mechanism imports no
// first-party module outside utils/ and no third-party package off the everywhere list; only
// repositories (and bootstrap) import a mechanism — never a provider or generated code.
// =====================================================================================

const MECHANISM_SLUG = "infrastructure-holds-only-adapters";

function normDir(d: string): string {
  return d.replace(/^\.\//, "").replace(/\/+$/, "");
}

/** `a` equals, contains or is contained by `b` (POSIX dir paths relative to srcRoot). */
function overlaps(a: string, b: string): boolean {
  return a === b || a.startsWith(`${b}/`) || b.startsWith(`${a}/`);
}

/** Validates `mechanismDirs` entries: strictly under the infrastructure ring path, disjoint from
 * providersDir, repositoriesDir, every generated dir and the settings module, no duplicates. Returns
 * the valid entries (only these widen CA-22) and one line-0 config finding per invalid entry. */
function validMechanismDirs(ctx: Ctx): { valid: string[]; findings: Finding[] } {
  const cfg = ctx.config;
  const infra = normDir(cfg.archRings["infrastructure"]?.path ?? "infrastructure");
  const settingsRel = toPosix(path.relative(ctx.srcRoot, path.resolve(ctx.repoRoot, cfg.settingsFile)));
  const reserved = [cfg.providersDir, cfg.repositoriesDir, ...cfg.generatedDirs].map(normDir);
  const valid: string[] = [];
  const findings: Finding[] = [];
  const seen = new Set<string>();
  for (const declared of cfg.mechanismDirs) {
    const mech = normDir(declared);
    const ok =
      !seen.has(mech) &&
      mech.startsWith(`${infra}/`) &&
      !reserved.some((r) => overlaps(mech, r)) &&
      !overlaps(mech, settingsRel);
    seen.add(mech);
    if (ok) {
      valid.push(mech);
      continue;
    }
    findings.push(
      makeFinding(
        "CA-22",
        MECHANISM_SLUG,
        `${cfg.srcRoot}/${mech}`,
        0,
        `mechanism dir \`${mech}\` must be a sub-dir of infrastructure/ disjoint from providers/, repositories/ and generated dirs`,
        "declare each mechanism once, as its own dir under infrastructure/ (e.g. infrastructure/write-behind) " +
          "that neither overlaps providers/, repositories/, a generated dir nor holds the settings module",
        mech,
      ),
    );
  }
  return { valid, findings };
}

/** Hand-written files plus generated-dir files: the walk behind `ctx.files()` skips generated dirs,
 * but generated code may not import a mechanism either. */
function filesWithGenerated(ctx: Ctx): string[] {
  const out = [...ctx.files()];
  const walk = (dir: string): void => {
    if (!fs.existsSync(dir)) return;
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      if (entry.name === "node_modules" || entry.name.startsWith(".")) continue;
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) walk(full);
      else if (entry.isFile() && /\.tsx?$/.test(entry.name) && !entry.name.endsWith(".d.ts")) out.push(full);
    }
  };
  for (const g of ctx.config.generatedDirs) walk(path.join(ctx.srcRoot, normDir(g)));
  return out;
}

/** Per valid mechanism dir: it must match a file (a moved dir must not pass empty); its files import
 * no first-party module outside utils/ or its own dir, and no third-party package off
 * `thirdpartyAllowEverywhere` (`node:` builtins are fine); no provider or generated file imports it. */
function mechanismFindings(ctx: Ctx, mechanismDirs: string[]): Finding[] {
  const findings: Finding[] = [];
  const everywhere = new Set(ctx.config.thirdpartyAllowEverywhere.map((e) => e.module));
  for (const mech of mechanismDirs) {
    const mechAbs = path.join(ctx.srcRoot, mech);
    const files = ctx.files().filter((f) => toPosix(path.relative(ctx.srcRoot, f)).startsWith(`${mech}/`));
    if (files.length === 0) {
      findings.push(
        makeFinding(
          "CA-22",
          MECHANISM_SLUG,
          `${ctx.config.srcRoot}/${mech}`,
          0,
          `mechanism dir \`${mech}\` matches no source file`,
          "fix the mechanismDirs entry if the dir moved, or delete it",
          mech,
        ),
      );
    }
    for (const file of files) {
      for (const edge of ctx.importEdges(file)) {
        if (edge.resolvedRing === null) {
          if (edge.specifier.startsWith(".") || isBuiltin(edge.specifier)) continue;
          const top = topLevelPackage(edge.specifier);
          if (everywhere.has(top)) continue;
          findings.push(
            makeFinding(
              "CA-22",
              MECHANISM_SLUG,
              ctx.relPath(file),
              edge.line,
              `mechanism dir \`${mech}\` imports third-party \`${top}\`; a mechanism is stdlib-only`,
              "move the tech-specific code into a repository under repositories/ that composes the mechanism, " +
                "or add the package to thirdpartyAllowEverywhere if it meets the everywhere criteria (RP-2)",
              stem(file),
            ),
          );
          continue;
        }
        if (edge.resolvedRing === "utils") continue;
        if (edge.resolvedPath && edge.resolvedPath.startsWith(mechAbs + path.sep)) continue;
        findings.push(
          makeFinding(
            "CA-22",
            MECHANISM_SLUG,
            ctx.relPath(file),
            edge.line,
            `mechanism dir \`${mech}\` imports \`${edge.specifier}\`; a mechanism knows no store, entity or port`,
            "move the store/entity/port knowledge into a repository under repositories/ that composes the mechanism",
            stem(file),
          ),
        );
      }
    }
  }
  const composerForbidden = [ctx.config.providersDir, ...ctx.config.generatedDirs].map((d) => `${normDir(d)}/`);
  for (const file of filesWithGenerated(ctx)) {
    const rel = toPosix(path.relative(ctx.srcRoot, file));
    if (!composerForbidden.some((p) => rel.startsWith(p))) continue;
    for (const edge of ctx.importEdges(file)) {
      if (!edge.resolvedPath) continue;
      const target = toPosix(path.relative(ctx.srcRoot, edge.resolvedPath));
      const mech = mechanismDirs.find((m) => target.startsWith(`${m}/`));
      if (mech === undefined || rel.startsWith(`${mech}/`)) continue;
      findings.push(
        makeFinding(
          "CA-22",
          MECHANISM_SLUG,
          ctx.relPath(file),
          edge.line,
          `provider imports mechanism \`${mech}\`; only repositories compose a mechanism`,
          "compose the mechanism in a repository under repositories/ (wired in bootstrap); a provider owns only lifecycle/SDK",
          stem(file),
        ),
      );
    }
  }
  return findings;
}

export function checkCA22(ctx: Ctx): Finding[] {
  const { valid, findings: configFindings } = validMechanismDirs(ctx);
  const findings: Finding[] = [...configFindings, ...mechanismFindings(ctx, valid)];
  const allowedPrefixes = [
    ctx.config.providersDir,
    ctx.config.repositoriesDir,
    ...ctx.config.generatedDirs,
    ...valid,
  ].map((d) => `${normDir(d)}/`);
  const settingsFile = path.resolve(ctx.repoRoot, ctx.config.settingsFile);
  for (const file of ctx.files()) {
    if (ctx.ringOfPath(file) !== "infrastructure") continue;
    if (path.resolve(file) === settingsFile) continue;
    const rel = toPosix(path.relative(ctx.srcRoot, file));
    if (allowedPrefixes.some((p) => rel.startsWith(p))) continue;
    findings.push(
      makeFinding(
        "CA-22",
        MECHANISM_SLUG,
        ctx.relPath(file),
        0,
        `loose module in infrastructure/ outside ${ctx.config.providersDir}/ and ${ctx.config.repositoriesDir}/`,
        "move it: lifecycle/SDK → providers/, implements a port over a provider → repositories/, " +
          "tech-agnostic machinery shared by repositories → a declared mechanism dir (`mechanismDirs`), " +
          "triggers a use case → interfaces/<trigger>/; an adapter needing another store's capability → a narrow " +
          "interface owned by the consumer, satisfied structurally by the concrete repository, wired in bootstrap — never an import of it",
        stem(file),
      ),
    );
  }
  return findings;
}

// =====================================================================================
// CA-23 placement-manifest
//
// D: import contracts only police the folders they name, and nothing checked names — in chat-v2
// misplaced and misnamed classes landed with every gate green. A closed-world manifest closes it:
// every hand-written file under srcRoot matches exactly one `placements` row (first match wins),
// its exported top-level types fullmatch that row's `classNames`, no top-level type anywhere ends
// in a `bannedTypeSuffixes` entry, and no row is dead. Empty `placements` = not adopted (N/A).
// =====================================================================================

/** Glob -> anchored RegExp. `*` and `?` never cross `/`; `**` spans any depth (`**` + `/` may be empty). */
export function globToRegExp(glob: string): RegExp {
  let out = "";
  for (let i = 0; i < glob.length; i++) {
    const c = glob[i] as string;
    if (c === "*" && glob[i + 1] === "*") {
      if (glob[i + 2] === "/") {
        out += "(?:.*/)?";
        i += 2;
      } else {
        out += ".*";
        i += 1;
      }
    } else if (c === "*") {
      out += "[^/]*";
    } else if (c === "?") {
      out += "[^/]";
    } else {
      out += c.replace(/[.+^${}()|[\]\\]/g, "\\$&");
    }
  }
  return new RegExp(`^${out}$`);
}

interface TopLevelType {
  name: string;
  line: number;
  exported: boolean;
}

function topLevelTypes(ctx: Ctx, file: string): TopLevelType[] {
  const ts = ctx.ts;
  const sf = ctx.sourceFile(file);
  const decls: TopLevelType[] = [];
  const reExported = new Set<string>();
  for (const stmt of sf.statements) {
    if (
      ts.isClassDeclaration(stmt) ||
      ts.isInterfaceDeclaration(stmt) ||
      ts.isTypeAliasDeclaration(stmt) ||
      ts.isEnumDeclaration(stmt)
    ) {
      if (!stmt.name) continue; // `export default class {}` has no name to check
      const exported = (ts.getCombinedModifierFlags(stmt) & ts.ModifierFlags.Export) !== 0;
      decls.push({ name: stmt.name.text, line: ctx.lineOf(stmt, sf), exported });
    } else if (
      ts.isExportDeclaration(stmt) &&
      !stmt.moduleSpecifier &&
      stmt.exportClause &&
      ts.isNamedExports(stmt.exportClause)
    ) {
      for (const el of stmt.exportClause.elements) reExported.add((el.propertyName ?? el.name).text);
    }
  }
  return decls.map((d) => (reExported.has(d.name) ? { ...d, exported: true } : d));
}

export function checkCA23(ctx: Ctx): Finding[] | null {
  const placements = ctx.config.placements;
  if (placements.length === 0) return null;
  const compiled = placements.map((p) => ({
    placement: p,
    glob: globToRegExp(p.glob),
    names: p.classNames === null ? null : new RegExp(`^(?:${p.classNames})$`),
  }));
  const used = new Set<number>();
  const findings: Finding[] = [];
  const name = "placement-manifest";

  for (const file of ctx.files()) {
    const rel = ctx.relPath(file);
    const types = topLevelTypes(ctx, file);
    for (const t of types) {
      const suffix = ctx.config.bannedTypeSuffixes.find((s) => t.name.endsWith(s));
      if (suffix === undefined) continue;
      findings.push(
        makeFinding(
          "CA-23",
          name,
          rel,
          t.line,
          `top-level type \`${t.name}\` ends in banned suffix '${suffix}'`,
          "a loop that fires a use case is a *Timer/*Consumer in interfaces/<trigger>/",
          t.name,
        ),
      );
    }

    const idx = compiled.findIndex((c) => c.glob.test(rel));
    if (idx === -1) {
      findings.push(
        makeFinding(
          "CA-23",
          name,
          rel,
          0,
          "no placement matches this file",
          "no placement matches — find the row in the project's placement table; if none fits, STOP and ask. Never add a broad pattern to make this pass",
          stem(file),
        ),
      );
      continue;
    }
    used.add(idx);
    const row = compiled[idx];
    if (!row || !row.names) continue;
    for (const t of types) {
      if (!t.exported || row.names.test(t.name)) continue;
      findings.push(
        makeFinding(
          "CA-23",
          name,
          rel,
          t.line,
          `exported \`${t.name}\` does not match /${row.placement.classNames}/ of placement '${row.placement.role}' (${row.placement.glob})`,
          "rename it or move it to the directory its role belongs in",
          t.name,
        ),
      );
    }
  }

  compiled.forEach((c, i) => {
    if (used.has(i)) return;
    findings.push(
      makeFinding(
        "CA-23",
        name,
        c.placement.glob,
        0,
        `placement '${c.placement.role}' (${c.placement.glob}) matches no file`,
        "delete the dead placement",
        c.placement.role,
      ),
    );
  });
  return findings;
}

// =====================================================================================
// CA-24 sources-are-tracked
// =====================================================================================

// A source file matched by .gitignore is missing from every checkout and image while every test
// stays green (a `build/` package under a root `build` pattern). One `git check-ignore --stdin -v`
// over the hand-written sources plus the build files present. N/A outside a git work tree.

const BUILD_FILES = ["package.json", "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "Dockerfile"];

function trackedCandidates(ctx: Ctx): string[] {
  const rootEntries = fs.readdirSync(ctx.repoRoot, { withFileTypes: true }).filter((e) => e.isFile());
  const buildFiles = rootEntries
    .map((e) => e.name)
    .filter((n) => BUILD_FILES.includes(n) || /^tsconfig.*\.json$/.test(n));
  return [...ctx.files().map((f) => ctx.relPath(f)), ...buildFiles].sort();
}

function insideGitWorkTree(root: string): boolean {
  const probe = spawnSync("git", ["rev-parse", "--is-inside-work-tree"], { cwd: root, encoding: "utf8" });
  return probe.error === undefined && probe.status === 0 && probe.stdout.trim() === "true";
}

export function checkCA24(ctx: Ctx): Finding[] | null {
  if (!insideGitWorkTree(ctx.repoRoot)) return null;
  const name = "sources-are-tracked";
  const input = `${trackedCandidates(ctx).join("\n")}\n`;
  const run = spawnSync("git", ["check-ignore", "--stdin", "-v"], { cwd: ctx.repoRoot, input, encoding: "utf8" });
  if (run.status === 1) return [];
  if (run.status !== 0) {
    return [
      makeFinding(
        "CA-24",
        name,
        ".gitignore",
        0,
        `git check-ignore failed (exit ${run.status ?? -1}): ${(run.stderr || String(run.error ?? "")).trim()}`,
        "fix the git error and rerun",
      ),
    ];
  }
  const findings: Finding[] = [];
  for (const line of run.stdout.split("\n")) {
    const tab = line.indexOf("\t");
    if (tab < 0) continue;
    const source = line.slice(0, tab);
    const ignored = line.slice(tab + 1);
    // `-v` also prints paths a `!pattern` re-includes; those are not ignored.
    if (/^.*?:\d+:!/.test(source)) continue;
    findings.push(
      makeFinding(
        "CA-24",
        name,
        ignored,
        0,
        `\`${ignored}\` is ignored by \`${source}\``,
        "rename the package after what it holds (`build_info`, not `build`) or narrow the .gitignore pattern",
        ignored,
      ),
    );
  }
  return findings.sort((a, b) => a.path.localeCompare(b.path));
}

// =====================================================================================
// CA-25 named-predicates-over-negated-compounds
// =====================================================================================

// `!(a && b)` hides the condition's meaning; a named predicate states it. Only the negated-compound
// half is mechanical: the De Morgan form `!a || !b` is an ordinary guard, left to review.

function isLogicalCompound(ts: TSModule, node: import("typescript/ast").Expression): boolean {
  const inner = unwrapParens(ts, node);
  if (!ts.isBinaryExpression(inner)) return false;
  const op = inner.operatorToken.kind;
  return op === ts.SyntaxKind.AmpersandAmpersandToken || op === ts.SyntaxKind.BarBarToken;
}

function isNegatedCompound(ts: TSModule, node: TSNode): boolean {
  return (
    ts.isPrefixUnaryExpression(node) &&
    node.operator === ts.SyntaxKind.ExclamationToken &&
    isLogicalCompound(ts, node.operand)
  );
}

export function checkCA25(ctx: Ctx): Finding[] | null {
  if (!ctx.config.negatedCompoundCheck) return null;
  const ts = ctx.ts;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (isNegatedCompound(ts, node)) {
        findings.push(
          makeFinding(
            "CA-25",
            "named-predicates-over-negated-compounds",
            ctx.relPath(file),
            ctx.lineOf(node, sf),
            "`!(...)` over an &&/||",
            "extract a named predicate (`while (!this.drained())`); never De Morgan it into `!a || !b`",
            stem(file),
          ),
        );
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }
  return findings;
}

// =====================================================================================
// CA-30 no-flag-arguments
// =====================================================================================

// A boolean parameter leaves half of a rule in the callers that work the flag out. Flagged: the
// parameters of function declarations, methods, constructors (parameter properties included),
// method signatures of interfaces and type literals, and a function expression or arrow function
// that initialises a variable or a class property. Not flagged: `set` accessors, a function-typed
// parameter or property, and anything inside a function body or passed inline as an argument (a
// closure or a callback: its signature is its caller's).

const CA30_FIX = "pass what the flag was worked out from, a named value, or split the function in two (CA-30)";

type TSParameter = import("typescript/ast").ParameterDeclaration;

function isNullishTypeNode(ts: TSModule, typeNode: import("typescript/ast").TypeNode): boolean {
  return (
    typeNode.kind === ts.SyntaxKind.UndefinedKeyword ||
    typeNode.kind === ts.SyntaxKind.NullKeyword ||
    (ts.isLiteralTypeNode(typeNode) && typeNode.literal.kind === ts.SyntaxKind.NullKeyword)
  );
}

/** `boolean`, or a union of `boolean` with `undefined` / `null` only. */
function isBooleanTypeNode(ts: TSModule, typeNode: import("typescript/ast").TypeNode): boolean {
  if (typeNode.kind === ts.SyntaxKind.BooleanKeyword) return true;
  if (!ts.isUnionTypeNode(typeNode)) return false;
  const others = typeNode.types.filter((member) => member.kind !== ts.SyntaxKind.BooleanKeyword);
  return others.length < typeNode.types.length && others.every((member) => isNullishTypeNode(ts, member));
}

/** A parameter typed `boolean` (optional or nullable included) or defaulting to a literal true/false. */
function isBooleanParameter(ts: TSModule, param: TSParameter): boolean {
  if (param.type !== undefined && isBooleanTypeNode(ts, param.type)) return true;
  const initializerKind = param.initializer?.kind;
  return initializerKind === ts.SyntaxKind.TrueKeyword || initializerKind === ts.SyntaxKind.FalseKeyword;
}

export function checkCA30(ctx: Ctx): Finding[] | null {
  if (!ctx.config.flagArgumentCheck) return null;
  const ts = ctx.ts;
  const findings: Finding[] = [];
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    const report = (name: string, parameters: Iterable<TSParameter>, at: TSNode): void => {
      for (const param of parameters) {
        if (!isBooleanParameter(ts, param)) continue;
        findings.push(
          makeFinding(
            "CA-30",
            "no-flag-arguments",
            ctx.relPath(file),
            ctx.lineOf(at, sf),
            `\`${name}\` takes the boolean parameter \`${param.name.getText(sf)}\``,
            CA30_FIX,
            name,
          ),
        );
      }
    };
    // `owner` is the class, interface or type alias whose member `node` is ("" elsewhere).
    const visit = (node: TSNode, owner: string): void => {
      const member = (name: string): string => (owner ? `${owner}.${name}` : name);
      if (ts.isFunctionDeclaration(node)) {
        report(node.name?.getText(sf) ?? "(anonymous)", node.parameters, node.name ?? node);
        return;
      }
      if (ts.isMethodDeclaration(node) || ts.isMethodSignature(node)) {
        report(member(node.name.getText(sf)), node.parameters, node.name);
        return;
      }
      if (ts.isConstructorDeclaration(node)) {
        report(member("constructor"), node.parameters, node);
        return;
      }
      if (ts.isVariableDeclaration(node) || ts.isPropertyDeclaration(node)) {
        const initializer = node.initializer === undefined ? undefined : unwrapParens(ts, node.initializer);
        if (initializer !== undefined && (ts.isArrowFunction(initializer) || ts.isFunctionExpression(initializer))) {
          const name = node.name.getText(sf);
          report(ts.isPropertyDeclaration(node) ? member(name) : name, initializer.parameters, node.name);
          return;
        }
      }
      const kind = node.kind;
      if (
        ts.isArrowFunction(node) ||
        ts.isFunctionExpression(node) ||
        kind === ts.SyntaxKind.GetAccessor ||
        kind === ts.SyntaxKind.SetAccessor
      ) {
        return; // a callback written inline, or an accessor: neither is flagged, and a body is never entered
      }
      let childOwner = "";
      if (ts.isClassDeclaration(node) || kind === ts.SyntaxKind.ClassExpression) {
        childOwner = (node as import("typescript/ast").ClassDeclaration).name?.getText(sf) ?? "(anonymous)";
      } else if (ts.isInterfaceDeclaration(node) || ts.isTypeAliasDeclaration(node)) {
        childOwner = node.name.getText(sf);
      } else if (kind === ts.SyntaxKind.TypeLiteral) {
        childOwner = owner; // `type Port = { turn(on: boolean): void }` names its methods `Port.turn`
      }
      ts.forEachChild(node, (child) => visit(child, childOwner));
    };
    visit(sf, "");
  }
  return findings;
}

// =====================================================================================
// RP-1 / RP-5 meta-checks
// =====================================================================================

export function checkRp1RingRegistry(ctx: Ctx): Finding[] {
  const findings: Finding[] = [];
  const registered = new Set(Object.values(ctx.config.archRings).map((c) => c.path.split("/")[0]));
  const generatedTops = new Set(ctx.config.generatedDirs.map((d) => d.split("/")[0]));

  if (fs.existsSync(ctx.srcRoot)) {
    const entries = fs
      .readdirSync(ctx.srcRoot, { withFileTypes: true })
      .filter((e) => e.isDirectory())
      .sort((a, b) => a.name.localeCompare(b.name));
    for (const entry of entries) {
      if (registered.has(entry.name) || generatedTops.has(entry.name)) continue;
      findings.push(
        makeFinding(
          "RP-1",
          "ring-registry",
          ctx.relPath(path.join(ctx.srcRoot, entry.name)),
          0,
          `unknown package '${entry.name}' under ${ctx.config.srcRoot}`,
          "register it as a ring in arch-checks.ts's defaultConfig().archRings, or add it to generatedDirs (RP-1)",
          entry.name,
        ),
      );
    }
  }

  for (const [ringName, cfg] of Object.entries(ctx.config.archRings)) {
    const ringDir = path.join(ctx.srcRoot, cfg.path);
    const prefix = `${cfg.path}/`;
    const matched = fs.existsSync(ringDir)
      ? ctx.files().filter((f) => toPosix(path.relative(ctx.srcRoot, f)).startsWith(prefix))
      : [];
    if (matched.length === 0) {
      findings.push(
        makeFinding(
          "RP-1",
          "ring-registry",
          ctx.relPath(ringDir),
          0,
          `ring '${ringName}' matched no files`,
          "a moved or renamed ring must not pass empty — update defaultConfig().archRings (RP-1)",
          ringName,
        ),
      );
    }
  }
  return findings;
}

export function checkRp5WiringModule(ctx: Ctx): Finding[] {
  const wiringPath = path.join(ctx.repoRoot, ctx.config.wiringModule);
  if (fs.existsSync(wiringPath)) return [];
  return [
    makeFinding(
      "RP-5",
      "wiring-module",
      ctx.config.wiringModule,
      0,
      `wiring module not found at ${ctx.config.wiringModule}`,
      "update defaultConfig().wiringModule (RP-5)",
      "wiringModule",
    ),
  ];
}

// =====================================================================================
// Rule registry — the §Checks table `lang/typescript.md` documents.
// =====================================================================================

export const MECHANICAL_CHECKS: Record<string, (ctx: Ctx) => Finding[] | null> = {
  "CA-01": checkCA01,
  "CA-02": checkCA02,
  "CA-03": checkCA03,
  "CA-04": checkCA04,
  "CA-05": checkCA05,
  "CA-06": checkCA06,
  "CA-07": checkCA07,
  "CA-08": checkCA08,
  "CA-09": checkCA09,
  "CA-10": checkCA10,
  "CA-11": checkCA11,
  "CA-12": checkCA12,
  "CA-13": checkCA13,
  "CA-14": checkCA14,
  "CA-15": checkCA15,
  "CA-16": checkCA16,
  "CA-17": checkCA17,
  "CA-18": checkCA18, // returns null (n/a) when not adopted
  "CA-21": checkCA21,
  "CA-22": checkCA22,
  "CA-23": checkCA23, // returns null (n/a) when not adopted
  "CA-24": checkCA24, // returns null (n/a) outside a git work tree
  "CA-25": checkCA25, // returns null (n/a) when negatedCompoundCheck is false
  "CA-30": checkCA30, // returns null (n/a) when flagArgumentCheck is false
};

export const SEVERITY: Record<string, string> = {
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
  "CA-21": "S1",
  "CA-22": "S1",
  "CA-23": "S3",
  "CA-24": "S4",
  "CA-25": "S4",
  "CA-30": "S4",
  "RP-1": "S1",
  "RP-3": "S1",
  "RP-4": "S1",
  "RP-5": "S1",
};

// =====================================================================================
// Unlayered mode — no ring directories at all: run a smell scan instead (SKILL.md §audit,
// references/refactor-playbook.md step 1).
// =====================================================================================

/**
 * Whether this project has (started) adopting the ring layout. A SINGLE matching top-level
 * directory is not enough evidence on its own: "utils" (and, to a lesser extent, "domain") are
 * common generic directory names in codebases that never adopted Clean Architecture at all — a
 * vibe-coded service with a `src/utils/` grab-bag would otherwise be misclassified as "layered"
 * and get buried in RP-1 "unknown package" noise for every one of its OTHER directories instead
 * of the smell scan it actually needs (found auditing `chat-service`, which has exactly this
 * shape: `src/utils/` alongside a dozen unrelated top-level dirs). Requiring at least TWO
 * matching ring tops — or one match plus the wiring module actually being in place — keeps a
 * single coincidental name from flipping the whole audit mode.
 */
export function hasAnyRing(ctx: Ctx): boolean {
  if (!fs.existsSync(ctx.srcRoot)) return false;
  const tops = new Set(
    fs
      .readdirSync(ctx.srcRoot, { withFileTypes: true })
      .filter((d) => d.isDirectory())
      .map((d) => d.name),
  );
  const ringTops = new Set(Object.values(ctx.config.archRings).map((c) => c.path.split("/")[0]));
  const matched = [...tops].filter((t) => ringTops.has(t));
  if (matched.length >= 2) return true;
  if (matched.length === 1 && fs.existsSync(path.join(ctx.repoRoot, ctx.config.wiringModule))) return true;
  return false;
}

const IO_HINTS = /\b(fetch\(|http\.|https\.|fs\.|require\(|process\.env|axios\.|client\.|\.query\(|\.execute\(|\.connect\(|net\.|dgram\.)/;

export function smellScan(ctx: Ctx): Finding[] {
  const ts = ctx.ts;
  const findings: Finding[] = [];

  // service locator + module-global mutable state (CA-09 shape, already unscoped)
  findings.push(...checkCA09(ctx));
  // import guards (CA-10 shape, already unscoped)
  findings.push(...checkCA10(ctx));

  // CA-12 shape, unscoped (no ring filter — checkCA12 filters by contractOwningRings, which is
  // empty in unlayered mode anyway, so reimplement the same two patterns without that filter)
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isBinaryExpression(node) && node.operatorToken.kind === ts.SyntaxKind.QuestionQuestionToken) {
        const left = node.left;
        const asAny = asAnyPropertyAccess(ts, left, sf);
        if (asAny) {
          findings.push(
            makeFinding(
              "CA-12",
              "read-ports-directly",
              ctx.relPath(file),
              ctx.lineOf(node, sf),
              `(${asAny.expression.getText(sf)} as any).${(left as import("typescript/ast").PropertyAccessExpression).name.getText(sf)} ?? …`,
              "name the member on the interface you own and read it directly",
              stem(file),
            ),
          );
        }
      }
      if (
        ts.isConditionalExpression(node) &&
        ts.isBinaryExpression(node.condition) &&
        node.condition.operatorToken.kind === ts.SyntaxKind.InKeyword &&
        ts.isStringLiteralLike(node.condition.left) &&
        isMemberAccessTarget(ts, node.condition.right)
      ) {
        findings.push(
          makeFinding(
            "CA-12",
            "read-ports-directly",
            ctx.relPath(file),
            ctx.lineOf(node, sf),
            `'${node.condition.left.text}' in … ? … : …`,
            "name the member on the interface you own and read it directly",
            stem(file),
          ),
        );
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }

  // CA-18 shape, unscoped (always scanned in smell mode, regardless of queriesDir)
  const sqlPattern = new RegExp(ctx.config.sqlKeywordPattern, "i");
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isStringLiteralLike(node) && looksLikeSql(node.text, sqlPattern)) {
        findings.push(
          makeFinding(
            "CA-18",
            "queries-outside-code",
            ctx.relPath(file),
            ctx.lineOf(node, sf),
            "SQL keyword in a string literal",
            "move to a named query file, generate typed code",
            stem(file),
          ),
        );
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }

  // while(true)/for(;;)/setInterval outside an obvious entry point (CA-17 shape, unscoped)
  for (const file of ctx.files()) {
    const base = path.basename(file);
    if (base === "main.ts" || base === "index.ts") continue;
    const sf = ctx.sourceFile(file);
    const lines = sf.text.split("\n");
    const visit = (node: TSNode): void => {
      if ((ts.isWhileStatement(node) || ts.isForStatement(node)) && isUnboundedLoop(ts, node, sf)) {
        const line = ctx.lineOf(node, sf);
        findings.push(
          makeFinding(
            "CA-17",
            "triggers-outside-use-cases",
            ctx.relPath(file),
            line,
            lines[line - 1]?.trim() ?? "",
            "put the loop behind a timer class in an entry-point layer that calls the logic inward",
            stem(file),
          ),
        );
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }

  // top-level function/arrow-const whose body looks like it does I/O (CA-06 shape, heuristic)
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    for (const stmt of sf.statements) {
      let name: string | null = null;
      let bodyNode: TSNode | undefined;
      if (ts.isFunctionDeclaration(stmt) && stmt.name && stmt.body) {
        name = stmt.name.text;
        bodyNode = stmt.body;
      } else if (ts.isVariableStatement(stmt)) {
        for (const decl of stmt.declarationList.declarations) {
          if (
            ts.isIdentifier(decl.name) &&
            decl.initializer &&
            (ts.isArrowFunction(decl.initializer) || ts.isFunctionExpression(decl.initializer))
          ) {
            name = decl.name.text;
            bodyNode = decl.initializer.body;
          }
        }
      }
      if (name && bodyNode) {
        const bodyText = bodyNode.getText(sf);
        if (IO_HINTS.test(bodyText)) {
          findings.push(
            makeFinding(
              "CA-06",
              "no-free-functions",
              ctx.relPath(file),
              ctx.lineOf(stmt, sf),
              `top-level function \`${name}\` appears to do I/O`,
              "fold into a class as a method; the class's constructor takes its collaborators",
              name,
            ),
          );
        }
      }
    }
  }

  // constructors instantiating collaborators (CA-05 shape, heuristic)
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (ts.isClassDeclaration(node)) {
        const clsName = node.name?.getText(sf) ?? "(anonymous)";
        const ctorMember = node.members.find((m) => ts.isConstructorDeclaration(m));
        if (ctorMember) {
          const scan = (n: TSNode): void => {
            if (ts.isNewExpression(n) && ts.isIdentifier(n.expression)) {
              const fname = n.expression.text;
              if (/^[A-Z]/.test(fname) && !["Error", "TypeError", "RangeError"].includes(fname)) {
                findings.push(
                  makeFinding(
                    "CA-05",
                    "constructor-injection",
                    ctx.relPath(file),
                    ctx.lineOf(n, sf),
                    `${clsName}.constructor constructs \`new ${fname}(...)\` itself`,
                    "take it as a constructor parameter; build it at the composition root",
                    `${clsName}.constructor`,
                  ),
                );
              }
            }
            ts.forEachChild(n, scan);
          };
          scan(ctorMember);
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }

  // process.env reads scattered outside a single settings module (CA-08 shape)
  for (const file of ctx.files()) {
    const sf = ctx.sourceFile(file);
    const visit = (node: TSNode): void => {
      if (
        ts.isPropertyAccessExpression(node) &&
        ts.isPropertyAccessExpression(node.expression) &&
        node.expression.name.getText(sf) === "env" &&
        ts.isIdentifier(node.expression.expression) &&
        node.expression.expression.text === "process"
      ) {
        findings.push(
          makeFinding(
            "CA-08",
            "config-as-values",
            ctx.relPath(file),
            ctx.lineOf(node, sf),
            node.getText(sf),
            "consolidate env reads into one settings module read at the entry point",
            stem(file),
          ),
        );
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
  }

  return dedupeFindings(findings);
}

// =====================================================================================
// Orchestration: RP-3 exceptions, RP-4 baseline ratchet, report, CLI
// =====================================================================================

export function applyExceptions(
  findings: Finding[],
  exceptions: ArchException[],
): { kept: Finding[]; stale: Finding[] } {
  const kept: Finding[] = [];
  const matchedIdx = new Set<number>();
  for (const f of findings) {
    const key = findingKey(f);
    let hit = false;
    for (let i = 0; i < exceptions.length; i++) {
      const exc = exceptions[i];
      if (exc && exc.rule === f.ruleId && exc.path !== "" && key.includes(exc.path)) {
        matchedIdx.add(i);
        hit = true;
        break;
      }
    }
    if (!hit) kept.push(f);
  }
  const stale: Finding[] = [];
  exceptions.forEach((exc, i) => {
    if (matchedIdx.has(i)) return;
    stale.push(
      makeFinding(
        "RP-3",
        "exception-hygiene",
        exc.path,
        0,
        `exception ${exc.rule} ${exc.path} matches nothing`,
        "delete this exception (RP-3)",
        exc.path,
      ),
    );
  });
  return { kept, stale };
}

export function applyBaseline(
  findings: Finding[],
  baselinePath: string,
): { newViolations: Finding[]; resolved: Finding[] } {
  if (!fs.existsSync(baselinePath)) return { newViolations: findings, resolved: [] };
  const entries = new Set(
    fs
      .readFileSync(baselinePath, "utf8")
      .split("\n")
      .map((l) => l.trim())
      .filter((l) => l && !l.startsWith("#")),
  );
  const currentKeys = new Set(findings.map(findingKey));
  const newViolations = findings.filter((f) => !entries.has(findingKey(f)));
  const resolvedKeys = [...entries].filter((k) => !currentKeys.has(k)).sort();
  const resolved = resolvedKeys.map((key) => {
    const afterRule = key.includes(" ") ? key.split(" ").slice(1).join(" ") : key;
    const pathPart = afterRule.split(":")[0] ?? afterRule;
    return makeFinding(
      "RP-4",
      "baseline-ratchet",
      pathPart,
      0,
      `baseline entry resolved: ${key}`,
      "remove it from the baseline file (RP-4)",
      key,
    );
  });
  return { newViolations, resolved };
}

/**
 * Collapse findings that are the same (ruleId, path, line, what) — e.g. CA-09's service-locator
 * scan matching two patterns on one line reported the same line twice. Order-preserving: keeps
 * the first occurrence. Mirrors the Python kit's `dedupe_findings`.
 */
export function dedupeFindings(findings: Finding[]): Finding[] {
  const seen = new Set<string>();
  const out: Finding[] = [];
  for (const f of findings) {
    const key = `${f.ruleId}\u0000${f.path}\u0000${f.line}\u0000${f.what}`;
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(f);
  }
  return out;
}

export function formatReport(findings: Finding[], naRules: string[]): string {
  const order: Record<string, number> = { S1: 0, S2: 1, S3: 2, S4: 3 };
  const sorted = [...findings].sort((a, b) => {
    const oa = order[SEVERITY[a.ruleId] ?? "S4"] ?? 4;
    const ob = order[SEVERITY[b.ruleId] ?? "S4"] ?? 4;
    if (oa !== ob) return oa - ob;
    if (a.ruleId !== b.ruleId) return a.ruleId.localeCompare(b.ruleId);
    if (a.path !== b.path) return a.path.localeCompare(b.path);
    return a.line - b.line;
  });
  const lines: string[] = [];
  for (const f of sorted) {
    lines.push(`FAIL  ${f.ruleId} ${f.name}  ${f.path}:${f.line}`);
    lines.push(`      what: ${f.what}`);
    lines.push(`      fix:  ${f.fix}`);
  }
  for (const ruleId of naRules) {
    lines.push(`N/A   ${ruleId}  not adopted by this project`);
  }
  return lines.join("\n");
}

interface CliArgs {
  root: string;
  config?: string;
  format: "text" | "json";
  writeBaseline: boolean;
}

function parseArgs(argv: string[]): CliArgs {
  let root: string | undefined;
  let config: string | undefined;
  let format: "text" | "json" = "text";
  let writeBaseline = false;
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--root") root = argv[++i];
    else if (a === "--config") config = argv[++i];
    else if (a === "--format") {
      const v = argv[++i];
      if (v === "text" || v === "json") format = v;
      else throw new Error(`--format must be "text" or "json", got "${v}"`);
    } else if (a === "--write-baseline") writeBaseline = true;
  }
  if (!root) throw new Error("--root is required");
  return { root, config, format, writeBaseline };
}

export async function main(argv: string[]): Promise<number> {
  const args = parseArgs(argv);
  const root = path.resolve(args.root);

  let config = root === OWN_PROJECT_ROOT ? projectConfig() : defaultConfig();
  if (args.config) {
    const overrides = JSON.parse(fs.readFileSync(args.config, "utf8")) as Partial<Config>;
    config = { ...config, ...overrides };
  }

  const tsMod = await loadTypeScript(root);
  const ctx = createCtx(tsMod, root, config);

  if (!hasAnyRing(ctx)) {
    const findings = smellScan(ctx);
    const header = "unlayered: smell scan; see references/refactor-playbook.md step 1";
    if (args.format === "json") {
      console.log(JSON.stringify({ header, findings }, null, 2));
    } else {
      console.log(header);
      console.log(formatReport(findings, []));
    }
    return findings.length ? 1 : 0;
  }

  const byRule: Record<string, Finding[] | null> = {};
  for (const [id, fn] of Object.entries(MECHANICAL_CHECKS)) byRule[id] = fn(ctx);
  const naRules = Object.entries(byRule)
    .filter(([, v]) => v === null)
    .map(([k]) => k);
  let allFindings: Finding[] = [];
  for (const v of Object.values(byRule)) if (v) allFindings = allFindings.concat(v);
  allFindings = allFindings.concat(checkRp1RingRegistry(ctx));
  allFindings = allFindings.concat(checkRp5WiringModule(ctx));
  allFindings = dedupeFindings(allFindings);

  const { kept, stale } = applyExceptions(allFindings, config.archExceptions);
  const baselinePath = path.join(root, config.baselineFile);

  if (args.writeBaseline) {
    const sortedKeys = kept.map(findingKey).sort();
    fs.writeFileSync(baselinePath, `${sortedKeys.join("\n")}\n`, "utf8");
    console.log(`wrote ${kept.length} entries to ${baselinePath}`);
    return 0;
  }

  const { newViolations, resolved } = applyBaseline(kept, baselinePath);
  const reportFindings = [...newViolations, ...stale, ...resolved];

  if (args.format === "json") {
    console.log(JSON.stringify(reportFindings, null, 2));
  } else {
    console.log(formatReport(reportFindings, naRules));
  }
  return reportFindings.length ? 1 : 0;
}

const isMain = process.argv[1] !== undefined && path.resolve(process.argv[1]) === path.resolve(fileURLToPath(import.meta.url));

// exitCode, not exit(): exit() can cut off stdout still draining into a pipe. `globalThis`
// because the `node:process` namespace import above is read-only.
if (isMain) {
  main(process.argv.slice(2))
    .then((code) => {
      globalThis.process.exitCode = code;
    })
    .catch((err) => {
      console.error(err);
      globalThis.process.exitCode = 1;
    });
}
