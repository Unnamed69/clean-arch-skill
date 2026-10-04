/**
 * Docs check: the repository knowledge base (AGENTS.md map + docs/ system of record) is complete,
 * linked and fresh. Separate from the architecture checks: no CA id, no ratchet. Layout and
 * fill-in templates: the clean-arch skill, `references/project-docs.md`. Content drift (a doc that
 * no longer matches the code) is the doc-gardening pass, not this check.
 *
 *   node tests/docs/docs-check.ts --root <repo> [--config <json>] [--format text|json]
 *
 * Stdlib only, erasable-only TypeScript (runs under Node's type stripping). Exit 1 on any
 * finding; every finding carries its remediation in `fix`. Mirrors
 * `templates/python/tests/docs/docs_check.py` and `templates/go/tools/docscheck/`.
 */

import { spawnSync } from "node:child_process";
import * as fs from "node:fs";
import * as path from "node:path";
import { fileURLToPath } from "node:url";

/** A generated doc: `command` (run by a shell from the repo root) prints its exact content. */
export interface Generator {
  readonly doc: string;
  readonly command: string;
}

/** Every path is relative to the repo (or service) root. */
export interface Config {
  readonly agentsFile: string;
  readonly agentsMaxLines: number;
  // AGENTS.md must link these: agents enter the knowledge base through the map.
  readonly agentsLinks: readonly string[];
  readonly requiredFiles: readonly string[];
  // Git does not track empty dirs: each needs a file (a `.gitkeep` at least).
  readonly requiredDirs: readonly string[];
  readonly docsDir: string;
  // Root of reachability: every docs/**/*.md is reachable from it through relative links.
  readonly docsIndex: string;
  // Link-checked besides docs/**.
  readonly linkCheckedFiles: readonly string[];
  // Frozen pre-existing docs: exempt from the link check; reachable only through `<legacyDir>/index.md`,
  // which must list every file in it. "" = none.
  readonly legacyDir: string;
  readonly generatedDir: string;
  readonly generators: readonly Generator[];
}

export function defaultConfig(): Config {
  return {
    agentsFile: "AGENTS.md",
    agentsMaxLines: 150,
    agentsLinks: ["docs/README.md", "ARCHITECTURE.md"],
    requiredFiles: [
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
    ],
    requiredDirs: ["docs/exec-plans/active", "docs/exec-plans/completed"],
    docsDir: "docs",
    docsIndex: "docs/README.md",
    linkCheckedFiles: ["AGENTS.md", "CLAUDE.md", "ARCHITECTURE.md"],
    legacyDir: "docs/legacy",
    generatedDir: "docs/generated",
    generators: [],
  };
}

export interface Finding {
  readonly check: string;
  readonly path: string;
  readonly line: number;
  readonly what: string;
  readonly fix: string;
}

export interface Link {
  readonly target: string;
  readonly line: number;
}

// ---- markdown links ---------------------------------------------------------------------------

const FENCE = /^ {0,3}(`{3,}|~{3,})/;
// A backtick run closed by the next run of the same length, non-empty content.
const CODE_SPAN = /(?<!`)(`+)(?!`).+?(?<!`)\1(?!`)/g;
const INLINE_LINK = /!?\[(?:[^[\]]|\[[^\]]*\])*\]\(\s*(?:<([^>]*)>|([^)\s]+))(?:\s+(?:"[^"]*"|'[^']*'))?\s*\)/g;
const REFERENCE_DEF = /^ {0,3}\[[^\]]+\]:\s*(?:<([^>]*)>|(\S+))/;
const SCHEME = /^[A-Za-z][A-Za-z0-9+.-]*:/;

/** Inline links, images and reference definitions outside fenced code and code spans. */
export function markdownLinks(text: string): Link[] {
  const links: Link[] = [];
  let fence: string | null = null;
  const lines = text.split(/\r?\n/);
  for (let i = 0; i < lines.length; i++) {
    const raw = lines[i] ?? "";
    const marker = FENCE.exec(raw)?.[1];
    if (fence !== null) {
      if (marker !== undefined && marker[0] === fence[0] && marker.length >= fence.length) fence = null;
      continue;
    }
    if (marker !== undefined) {
      fence = marker;
      continue;
    }
    const line = raw.replace(CODE_SPAN, (m) => " ".repeat(m.length));
    for (const m of line.matchAll(INLINE_LINK)) links.push({ target: m[1] ?? m[2] ?? "", line: i + 1 });
    const ref = REFERENCE_DEF.exec(line);
    if (ref) links.push({ target: ref[1] ?? ref[2] ?? "", line: i + 1 });
  }
  return links;
}

/** The repo path a link points at, or null for a URL, a bare anchor or an empty target. */
export function localTarget(target: string): string | null {
  const t = target.trim();
  if (t === "" || t.startsWith("#") || t.startsWith("//") || SCHEME.test(t)) return null;
  const bare = t.replace(/[?#].*$/, "");
  if (bare === "") return null;
  try {
    return decodeURIComponent(bare);
  } catch {
    return bare;
  }
}

// ---- filesystem helpers -----------------------------------------------------------------------

function isFile(p: string): boolean {
  return fs.statSync(p, { throwIfNoEntry: false })?.isFile() ?? false;
}

function isDir(p: string): boolean {
  return fs.statSync(p, { throwIfNoEntry: false })?.isDirectory() ?? false;
}

function read(p: string): string {
  return fs.readFileSync(p, "utf8");
}

function rel(root: string, abs: string): string {
  return path.relative(root, abs).split(path.sep).join("/");
}

function isUnder(abs: string, dirAbs: string): boolean {
  return abs === dirAbs || abs.startsWith(dirAbs + path.sep);
}

/** Every file under `dirAbs`, sorted; dot entries skipped. */
function walk(dirAbs: string): string[] {
  if (!isDir(dirAbs)) return [];
  const out: string[] = [];
  for (const entry of fs.readdirSync(dirAbs, { withFileTypes: true })) {
    if (entry.name.startsWith(".")) continue;
    const abs = path.join(dirAbs, entry.name);
    if (entry.isDirectory()) out.push(...walk(abs));
    else if (entry.isFile()) out.push(abs);
  }
  return out.sort();
}

function walkMarkdown(dirAbs: string): string[] {
  return walk(dirAbs).filter((f) => f.endsWith(".md"));
}

/** A link to a directory stands for its index.md (else README.md). */
function canonical(abs: string): string {
  if (!isDir(abs)) return abs;
  for (const name of ["index.md", "README.md"]) {
    if (isFile(path.join(abs, name))) return path.join(abs, name);
  }
  return abs;
}

function resolveLink(root: string, fromAbs: string, target: string): string {
  return target.startsWith("/") ? path.join(root, target) : path.resolve(path.dirname(fromAbs), target);
}

/** Canonical absolute paths of the local links in `fileAbs`. */
function linkedPaths(root: string, fileAbs: string): Set<string> {
  const out = new Set<string>();
  for (const link of markdownLinks(read(fileAbs))) {
    const t = localTarget(link.target);
    if (t !== null) out.add(canonical(resolveLink(root, fileAbs, t)));
  }
  return out;
}

function finding(check: string, p: string, line: number, what: string, fix: string): Finding {
  return { check, path: p, line, what, fix };
}

// ---- checks -----------------------------------------------------------------------------------

export function checkRequired(root: string, cfg: Config): Finding[] {
  const out: Finding[] = [];
  for (const f of cfg.requiredFiles) {
    if (isFile(path.join(root, f))) continue;
    out.push(
      finding(
        "required",
        f,
        0,
        `missing required file \`${f}\``,
        "write it from its fill-in template (clean-arch skill, references/project-docs.md) and link it from its index",
      ),
    );
  }
  for (const d of cfg.requiredDirs) {
    if (isDir(path.join(root, d))) continue;
    out.push(
      finding(
        "required",
        d,
        0,
        `missing required directory \`${d}/\``,
        "create it with an empty `.gitkeep` inside (git does not track empty directories)",
      ),
    );
  }
  return out;
}

export function checkAgentsSize(root: string, cfg: Config): Finding[] {
  const p = path.join(root, cfg.agentsFile);
  if (!isFile(p)) return [];
  const text = read(p);
  const lines = text === "" ? 0 : text.replace(/\r?\n$/, "").split(/\r?\n/).length;
  if (lines <= cfg.agentsMaxLines) return [];
  return [
    finding(
      "agents-size",
      cfg.agentsFile,
      cfg.agentsMaxLines + 1,
      `${cfg.agentsFile} has ${lines} lines (cap ${cfg.agentsMaxLines})`,
      `${cfg.agentsFile} is a map, not a manual: move the detail into the doc under ${cfg.docsDir}/ that owns it and link it (aim for ~100 lines)`,
    ),
  ];
}

export function checkReachable(root: string, cfg: Config): Finding[] {
  const out: Finding[] = [];
  const agentsAbs = path.join(root, cfg.agentsFile);
  if (isFile(agentsAbs)) {
    const linked = linkedPaths(root, agentsAbs);
    for (const want of cfg.agentsLinks) {
      if (linked.has(path.join(root, want))) continue;
      out.push(
        finding(
          "reachable",
          cfg.agentsFile,
          0,
          `${cfg.agentsFile} does not link \`${want}\``,
          `add a markdown link to it (\`[${want}](${want})\`): agents enter the knowledge base through ${cfg.agentsFile}`,
        ),
      );
    }
  }

  const indexAbs = path.join(root, cfg.docsIndex);
  if (!isFile(indexAbs)) return out; // reported by `required`
  const docsAbs = path.join(root, cfg.docsDir);
  const legacyAbs = cfg.legacyDir === "" ? null : path.join(root, cfg.legacyDir);
  const legacyIndexAbs = legacyAbs === null ? null : path.join(legacyAbs, "index.md");
  const frozen = (abs: string): boolean => legacyAbs !== null && isUnder(abs, legacyAbs) && abs !== legacyIndexAbs;

  const reached = new Set<string>([indexAbs]);
  const queue: string[] = [indexAbs];
  for (let cur = queue.shift(); cur !== undefined; cur = queue.shift()) {
    if (frozen(cur)) continue; // a frozen doc's own links are not followed
    for (const abs of linkedPaths(root, cur)) {
      if (reached.has(abs) || !abs.endsWith(".md") || !isFile(abs) || !isUnder(abs, docsAbs)) continue;
      reached.add(abs);
      queue.push(abs);
    }
  }

  const legacyExists = legacyAbs !== null && isDir(legacyAbs);
  const legacyIndexed = legacyExists && legacyIndexAbs !== null && isFile(legacyIndexAbs);
  if (legacyExists && !legacyIndexed) {
    out.push(
      finding(
        "reachable",
        `${cfg.legacyDir}/index.md`,
        0,
        `frozen legacy folder \`${cfg.legacyDir}/\` has no index.md`,
        `write ${cfg.legacyDir}/index.md listing every file in the folder (references/project-docs.md) and link it from ${cfg.docsIndex}`,
      ),
    );
  }
  const listed = legacyIndexed && legacyIndexAbs !== null ? linkedPaths(root, legacyIndexAbs) : new Set<string>();

  for (const f of walkMarkdown(docsAbs)) {
    if (frozen(f)) {
      if (legacyIndexed && !listed.has(f)) {
        out.push(
          finding(
            "reachable",
            rel(root, f),
            0,
            `legacy doc \`${rel(root, f)}\` is not listed in \`${cfg.legacyDir}/index.md\``,
            `add a row linking it to ${cfg.legacyDir}/index.md: the frozen folder is reachable only through its index`,
          ),
        );
      }
      continue;
    }
    if (reached.has(f)) continue;
    out.push(
      finding(
        "reachable",
        rel(root, f),
        0,
        `orphan doc: \`${rel(root, f)}\` is not reachable from \`${cfg.docsIndex}\``,
        `link it from its folder's index.md/README.md (or from ${cfg.docsIndex}); a doc no index reaches is a doc no agent reads`,
      ),
    );
  }
  return out;
}

export function checkLinks(root: string, cfg: Config): Finding[] {
  const docsAbs = path.join(root, cfg.docsDir);
  const legacyAbs = cfg.legacyDir === "" ? null : path.join(root, cfg.legacyDir);
  const legacyIndexAbs = legacyAbs === null ? null : path.join(legacyAbs, "index.md");
  const files = new Set<string>(cfg.linkCheckedFiles.map((f) => path.join(root, f)).filter(isFile));
  for (const f of walkMarkdown(docsAbs)) {
    if (legacyAbs !== null && isUnder(f, legacyAbs) && f !== legacyIndexAbs) continue; // frozen
    files.add(f);
  }
  const out: Finding[] = [];
  for (const file of files) {
    for (const link of markdownLinks(read(file))) {
      const t = localTarget(link.target);
      if (t === null) continue;
      const abs = resolveLink(root, file, t);
      if (fs.existsSync(abs)) continue;
      out.push(
        finding(
          "links",
          rel(root, file),
          link.line,
          `broken link \`${link.target}\` (no \`${rel(root, abs)}\`)`,
          "point it at an existing path, relative to the linking file, or drop it; after moving a doc, update every link to it",
        ),
      );
    }
  }
  return out;
}

function tail(text: string): string {
  const lines = text.trim().split(/\r?\n/);
  return lines.slice(-5).join(" | ");
}

export function checkGenerated(root: string, cfg: Config): Finding[] {
  const out: Finding[] = [];
  const declared = new Set<string>();
  for (const g of cfg.generators) {
    const docRel = path.posix.normalize(g.doc);
    declared.add(docRel);
    const abs = path.join(root, docRel);
    const regenerate = `\`${g.command} > ${docRel}\``;
    if (!isFile(abs)) {
      out.push(
        finding(
          "generated",
          docRel,
          0,
          `generated doc \`${docRel}\` is missing`,
          `generate it (${regenerate}) and list it in ${cfg.generatedDir}/README.md`,
        ),
      );
      continue;
    }
    const run = spawnSync(g.command, {
      cwd: root,
      shell: true,
      encoding: "utf8",
      timeout: 120_000,
      maxBuffer: 64 * 1024 * 1024,
    });
    if (run.error !== undefined || run.status !== 0) {
      const why = run.error !== undefined ? String(run.error) : tail(run.stderr ?? "");
      out.push(
        finding(
          "generated",
          docRel,
          0,
          `generator for \`${docRel}\` failed (exit ${run.status ?? "none"}: ${why})`,
          `fix \`${g.command}\` so it prints the doc on stdout and exits 0, then regenerate`,
        ),
      );
      continue;
    }
    if (read(abs) === run.stdout) continue;
    out.push(
      finding(
        "generated",
        docRel,
        0,
        `\`${docRel}\` is stale: it differs from the output of \`${g.command}\``,
        `regenerate it (${regenerate}) and commit it with the change that made it stale; never edit a generated doc by hand`,
      ),
    );
  }
  const generatedAbs = path.join(root, cfg.generatedDir);
  for (const f of walk(generatedAbs)) {
    const fRel = rel(root, f);
    if (f === path.join(generatedAbs, "README.md") || declared.has(fRel)) continue;
    out.push(
      finding(
        "generated",
        fRel,
        0,
        `\`${fRel}\` has no generator`,
        `declare it in the docs check config \`generators\` (doc + a command printing it), or move a hand-written doc out of ${cfg.generatedDir}/`,
      ),
    );
  }
  return out;
}

/** The docs checks, in report order. */
export const DOCS_CHECKS: Readonly<Record<string, (root: string, cfg: Config) => Finding[]>> = {
  required: checkRequired,
  "agents-size": checkAgentsSize,
  reachable: checkReachable,
  links: checkLinks,
  generated: checkGenerated,
};

export function runDocsChecks(root: string, cfg: Config = defaultConfig()): Finding[] {
  return Object.values(DOCS_CHECKS).flatMap((check) => check(root, cfg));
}

export function formatReport(findings: readonly Finding[]): string {
  const lines: string[] = [];
  for (const f of findings) {
    lines.push(`FAIL  docs ${f.check}  ${f.path}:${f.line}`);
    lines.push(`      what: ${f.what}`);
    lines.push(`      fix:  ${f.fix}`);
  }
  lines.push(`docs check: ${findings.length} finding(s)`);
  return lines.join("\n");
}

// ---- CLI --------------------------------------------------------------------------------------

export function main(argv: readonly string[]): number {
  let root: string | undefined;
  let configPath: string | undefined;
  let format = "text";
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === "--root") root = argv[++i];
    else if (a === "--config") configPath = argv[++i];
    else if (a === "--format") format = argv[++i] ?? "text";
  }
  if (root === undefined || (format !== "text" && format !== "json")) {
    console.error("usage: docs-check.ts --root <repo> [--config <json>] [--format text|json]");
    return 2;
  }
  let cfg = defaultConfig();
  if (configPath !== undefined) {
    cfg = { ...cfg, ...(JSON.parse(read(configPath)) as Partial<Config>) };
  }
  const findings = runDocsChecks(path.resolve(root), cfg);
  console.log(format === "json" ? JSON.stringify(findings, null, 2) : formatReport(findings));
  return findings.length > 0 ? 1 : 0;
}

const isMain = process.argv[1] !== undefined && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url);
// exitCode, not exit(): exit() can cut off stdout still draining into a pipe.
if (isMain) process.exitCode = main(process.argv.slice(2));
