/**
 * Self-test for `templates/typescript/tests/docs/docs-check.ts` (the docs check; no CA id).
 *
 * The clean fixture is the template's own knowledge base (`templates/typescript/{AGENTS.md,
 * CLAUDE.md, ARCHITECTURE.md, docs/}`); every failure mode runs on a temp copy of it with one
 * planted change. Mirrors `selftest/python/test_docs_check.py` and `selftest/go/docs_check_test.go`.
 */
import { spawnSync } from "node:child_process";
import * as fs from "node:fs";
import * as os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  checkAgentsSize,
  checkGenerated,
  checkLinks,
  checkReachable,
  checkRequired,
  defaultConfig,
  markdownLinks,
  runDocsChecks,
  type Config,
  type Finding,
} from "../../templates/typescript/tests/docs/docs-check.ts";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const TEMPLATE = path.resolve(HERE, "..", "..", "templates", "typescript");
const DOCS_CHECK = path.join(TEMPLATE, "tests", "docs", "docs-check.ts");
const KNOWLEDGE_BASE = ["AGENTS.md", "CLAUDE.md", "ARCHITECTURE.md", "docs"];
const CFG = defaultConfig();

/** A temp copy of the template's knowledge base; `plant` writes files (null deletes one). */
function kb(plant: Record<string, string | null> = {}): string {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "docs-check-"));
  for (const entry of KNOWLEDGE_BASE) {
    fs.cpSync(path.join(TEMPLATE, entry), path.join(root, entry), { recursive: true });
  }
  for (const [rel, body] of Object.entries(plant)) {
    const p = path.join(root, rel);
    if (body === null) {
      fs.rmSync(p, { recursive: true, force: true });
      continue;
    }
    fs.mkdirSync(path.dirname(p), { recursive: true });
    fs.writeFileSync(p, body);
  }
  return root;
}

function append(root: string, rel: string, text: string): void {
  fs.appendFileSync(path.join(root, rel), text);
}

function view(findings: Finding[]): [string, string, number][] {
  return findings.map((f) => [f.check, f.path, f.line]);
}

it("the template's knowledge base passes every docs check", () => {
  const found = runDocsChecks(TEMPLATE, CFG);
  expect(found, JSON.stringify(found, null, 2)).toEqual([]);
});

describe("required", () => {
  it("a missing required file fails, pointing at its template", () => {
    const found = checkRequired(kb({ "docs/SECURITY.md": null }), CFG);
    expect(view(found)).toEqual([["required", "docs/SECURITY.md", 0]]);
    expect(found[0]?.fix).toContain("references/project-docs.md");
  });

  it("a missing required directory fails, asking for a .gitkeep", () => {
    const found = checkRequired(kb({ "docs/exec-plans/completed": null }), CFG);
    expect(view(found)).toEqual([["required", "docs/exec-plans/completed", 0]]);
    expect(found[0]?.fix).toContain(".gitkeep");
  });
});

describe("agents-size", () => {
  it("150 lines pass; 151 fail at the first line over the cap", () => {
    expect(checkAgentsSize(kb({ "AGENTS.md": "x\n".repeat(150) }), CFG)).toEqual([]);
    const found = checkAgentsSize(kb({ "AGENTS.md": "x\n".repeat(151) }), CFG);
    expect(view(found)).toEqual([["agents-size", "AGENTS.md", 151]]);
    expect(found[0]?.what).toBe("AGENTS.md has 151 lines (cap 150)");
    expect(found[0]?.fix).toContain("map, not a manual");
  });
});

describe("reachable", () => {
  it("an unlinked doc is an orphan; linking it from its folder index fixes it", () => {
    const root = kb({ "docs/design-docs/orphan.md": "# Orphan\n" });
    const found = checkReachable(root, CFG);
    expect(view(found)).toEqual([["reachable", "docs/design-docs/orphan.md", 0]]);
    expect(found[0]?.fix).toContain("index.md");
    append(root, "docs/design-docs/index.md", "\n[orphan](orphan.md)\n");
    expect(checkReachable(root, CFG)).toEqual([]);
  });

  it("reachability is transitive (PLANS.md → plan → STATUS → brief) and a directory link means its index", () => {
    const root = kb({
      "docs/exec-plans/active/p/plan.md": "# P\n[status](STATUS.md)\n",
      "docs/exec-plans/active/p/STATUS.md": "# S\n[brief](packets/a.md)\n",
      "docs/exec-plans/active/p/packets/a.md": "# A\n",
      "docs/notes/index.md": "# Notes\n[b](b.md)\n",
      "docs/notes/b.md": "# B\n",
    });
    append(root, "docs/PLANS.md", "\n[p](exec-plans/active/p/plan.md)\n");
    append(root, "docs/README.md", "\n[notes](notes/)\n");
    expect(checkReachable(root, CFG)).toEqual([]);
    fs.writeFileSync(path.join(root, "docs/exec-plans/active/p/STATUS.md"), "# S\n");
    expect(view(checkReachable(root, CFG))).toEqual([["reachable", "docs/exec-plans/active/p/packets/a.md", 0]]);
  });

  it("AGENTS.md must link docs/README.md and ARCHITECTURE.md", () => {
    const found = checkReachable(kb({ "AGENTS.md": "# map\n[arch](ARCHITECTURE.md)\n" }), CFG);
    expect(view(found)).toEqual([["reachable", "AGENTS.md", 0]]);
    expect(found[0]?.what).toContain("docs/README.md");
  });
});

describe("frozen legacy folder", () => {
  const legacy = (): string => {
    const root = kb({
      "docs/legacy/index.md": "# Legacy\n[old](OLD.md)\n",
      "docs/legacy/OLD.md": "# Old\n[gone](../../nowhere.md)\n",
    });
    append(root, "docs/README.md", "\n[legacy](legacy/index.md)\n");
    return root;
  };

  it("is reachable through its index and exempt from the link check", () => {
    const root = legacy();
    expect(checkReachable(root, CFG)).toEqual([]);
    expect(checkLinks(root, CFG)).toEqual([]);
  });

  it("a legacy doc missing from its index fails", () => {
    const root = legacy();
    fs.writeFileSync(path.join(root, "docs/legacy/NEW.md"), "# New\n");
    const found = checkReachable(root, CFG);
    expect(view(found)).toEqual([["reachable", "docs/legacy/NEW.md", 0]]);
    expect(found[0]?.what).toContain("docs/legacy/index.md");
  });

  it("its index is link-checked", () => {
    const root = legacy();
    append(root, "docs/legacy/index.md", "[gone](GONE.md)\n");
    expect(view(checkLinks(root, CFG))).toEqual([["links", "docs/legacy/index.md", 3]]);
  });

  it("a legacy folder without an index fails once", () => {
    const root = kb({ "docs/legacy/OLD.md": "# Old\n" });
    expect(view(checkReachable(root, CFG))).toEqual([["reachable", "docs/legacy/index.md", 0]]);
  });

  it("an index nobody links is an orphan", () => {
    const root = kb({ "docs/legacy/index.md": "# Legacy\n[old](OLD.md)\n", "docs/legacy/OLD.md": "# Old\n" });
    expect(view(checkReachable(root, CFG))).toEqual([["reachable", "docs/legacy/index.md", 0]]);
  });
});

describe("links", () => {
  const NOTES = [
    "# Notes", // 1
    "[ok](index.md) [anchor](#x) [url](https://example.com) [mail](mailto:a@b.c) [dir](../generated/)", // 2
    "`[code](missing-in-code.md)` and ``a ` [x](missing-in-double.md) ``", // 3
    "```md", // 4
    "[fenced](missing-in-fence.md)", // 5
    "```", // 6
    '[broken](missing.md "title") [ok with anchor](index.md#top)', // 7
    "[ref]: ./gone.md", // 8
    "![img](img/missing.png)", // 9
    "",
  ].join("\n");

  it("fires on each broken target with its line; code, fences, URLs and anchors are skipped", () => {
    const root = kb({ "docs/references/notes.md": NOTES });
    append(root, "docs/references/index.md", "\n[notes](notes.md)\n");
    const found = checkLinks(root, CFG);
    expect(view(found)).toEqual([
      ["links", "docs/references/notes.md", 7],
      ["links", "docs/references/notes.md", 8],
      ["links", "docs/references/notes.md", 9],
    ]);
    expect(found[0]?.what).toBe("broken link `missing.md` (no `docs/references/missing.md`)");
  });

  it("covers AGENTS.md, CLAUDE.md and ARCHITECTURE.md", () => {
    const root = kb();
    append(root, "CLAUDE.md", "[gone](docs/gone.md)\n");
    append(root, "ARCHITECTURE.md", "[gone](docs/gone.md)\n");
    expect(view(checkLinks(root, CFG)).map(([check, p]) => [check, p])).toEqual([
      ["links", "CLAUDE.md"],
      ["links", "ARCHITECTURE.md"],
    ]);
  });

  it("markdownLinks keeps inline links, images and reference definitions only", () => {
    expect(markdownLinks(NOTES).map((l) => [l.target, l.line])).toEqual([
      ["index.md", 2],
      ["#x", 2],
      ["https://example.com", 2],
      ["mailto:a@b.c", 2],
      ["../generated/", 2],
      ["missing.md", 7],
      ["index.md#top", 7],
      ["./gone.md", 8],
      ["img/missing.png", 9],
    ]);
  });
});

describe("generated", () => {
  const withGenerator = (command: string): Config => ({
    ...CFG,
    generators: [{ doc: "docs/generated/schema.md", command }],
  });
  const generated = (body: string | null): string => kb({ "docs/generated/schema.md": body });

  it("a doc equal to its generator's output passes", () => {
    expect(checkGenerated(generated("v1\n"), withGenerator("printf 'v1\\n'"))).toEqual([]);
  });

  it("a stale doc fails with the regenerate command", () => {
    const found = checkGenerated(generated("v0\n"), withGenerator("printf 'v1\\n'"));
    expect(view(found)).toEqual([["generated", "docs/generated/schema.md", 0]]);
    expect(found[0]?.what).toContain("is stale");
    expect(found[0]?.fix).toContain("printf 'v1\\n' > docs/generated/schema.md");
  });

  it("a failing generator fails with its exit code and stderr", () => {
    const found = checkGenerated(generated("v1\n"), withGenerator("echo boom >&2; exit 3"));
    expect(view(found)).toEqual([["generated", "docs/generated/schema.md", 0]]);
    expect(found[0]?.what).toBe("generator for `docs/generated/schema.md` failed (exit 3: boom)");
  });

  it("a declared doc that is missing fails", () => {
    const found = checkGenerated(generated(null), withGenerator("printf 'v1\\n'"));
    expect(found[0]?.what).toBe("generated doc `docs/generated/schema.md` is missing");
  });

  it("a file under generated/ no generator declares fails", () => {
    const found = checkGenerated(generated("v1\n"), CFG);
    expect(view(found)).toEqual([["generated", "docs/generated/schema.md", 0]]);
    expect(found[0]?.what).toContain("has no generator");
  });
});

describe("CLI", () => {
  const cli = (...args: string[]) => spawnSync(process.execPath, [DOCS_CHECK, ...args], { encoding: "utf8" });

  it("exits 0 on the template and 1 on a broken copy, in the kit's FAIL / what / fix shape", () => {
    expect(cli("--root", TEMPLATE).status).toBe(0);
    const red = cli("--root", kb({ "docs/SECURITY.md": null }));
    expect(red.status).toBe(1);
    expect(red.stdout).toContain("FAIL  docs required  docs/SECURITY.md:0");
    expect(red.stdout).toContain("      fix:  ");
  });

  it("--format json and --config", () => {
    const root = generated("v0\n");
    const config = path.join(root, "docs-config.json");
    fs.writeFileSync(config, JSON.stringify({ generators: [{ doc: "docs/generated/schema.md", command: "printf 'v1\\n'" }] }));
    const run = cli("--root", root, "--config", config, "--format", "json");
    expect(run.status).toBe(1);
    const found = JSON.parse(run.stdout) as Finding[];
    expect(found.map((f) => f.check)).toEqual(["reachable", "generated"]);
  });

  it("a large report survives a pipe (exitCode, not exit())", () => {
    const orphans: Record<string, string> = {};
    for (let i = 0; i < 600; i++) orphans[`docs/design-docs/orphan-${i}.md`] = "# Orphan\n";
    const run = cli("--root", kb(orphans), "--format", "json");
    expect(run.stdout.length).toBeGreaterThan(128 * 1024);
    expect((JSON.parse(run.stdout) as Finding[]).length).toBe(600);
  });

  function generated(body: string): string {
    return kb({ "docs/generated/schema.md": body });
  }
});
