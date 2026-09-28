/**
 * Thin vitest wrapper over `arch-checks.ts` — one test per rule id, so `npm test` alone (no
 * extra CLI invocation) is the primary enforcement surface
 * (`references/enforcement-and-hooks.md` §Where checks run: "the normal test suite").
 *
 * CA-19 (support-helpers-typechecked) is not a separate test here: `tsconfig.json` includes
 * `tests/`, so `npm run typecheck` (`tsc --noEmit`) already fails on a signature drift in
 * `tests/support/` — the compiler covers it, matching `lang/typescript.md`'s CA-19 entry.
 */
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  applyBaseline,
  applyExceptions,
  checkRp1RingRegistry,
  checkRp5WiringModule,
  createCtx,
  loadTypeScript,
  MECHANICAL_CHECKS,
  projectConfig,
  type Finding,
} from "./arch-checks.ts";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const PROJECT_ROOT = path.resolve(HERE, "..", "..");
const CONFIG = projectConfig(); // defaults + this project's PROJECT_PLACEMENTS (CA-23)
const TS_MODULE = await loadTypeScript(PROJECT_ROOT);
const CTX = createCtx(TS_MODULE, PROJECT_ROOT, CONFIG);

function fmt(findings: Finding[]): string {
  return findings.map((f) => `${f.ruleId} ${f.path}:${f.line} ${f.what} -- ${f.fix}`).join("\n");
}

describe("architecture", () => {
  for (const ruleId of Object.keys(MECHANICAL_CHECKS).sort()) {
    it(`passes ${ruleId}`, () => {
      const check = MECHANICAL_CHECKS[ruleId];
      if (!check) throw new Error(`no check registered for ${ruleId}`);
      const findings = check(CTX);
      if (findings === null) return; // not adopted by this project (CA-18 with no queriesDir, CA-23 with no placements)
      const { kept } = applyExceptions(findings, CONFIG.archExceptions);
      const { newViolations } = applyBaseline(kept, path.join(PROJECT_ROOT, CONFIG.baselineFile));
      expect(newViolations, fmt(newViolations)).toEqual([]);
    });
  }

  it("RP-1 ring registry has no unregistered packages or empty rings", () => {
    const findings = checkRp1RingRegistry(CTX);
    expect(findings, fmt(findings)).toEqual([]);
  });

  it("RP-3 no stale exceptions", () => {
    let all: Finding[] = [];
    for (const fn of Object.values(MECHANICAL_CHECKS)) {
      const r = fn(CTX);
      if (r) all = all.concat(r);
    }
    const { stale } = applyExceptions(all, CONFIG.archExceptions);
    expect(stale, fmt(stale)).toEqual([]);
  });

  it("RP-4 baseline only shrinks", () => {
    let all: Finding[] = [];
    for (const fn of Object.values(MECHANICAL_CHECKS)) {
      const r = fn(CTX);
      if (r) all = all.concat(r);
    }
    const { kept } = applyExceptions(all, CONFIG.archExceptions);
    const { resolved } = applyBaseline(kept, path.join(PROJECT_ROOT, CONFIG.baselineFile));
    expect(resolved, fmt(resolved)).toEqual([]);
  });

  it("RP-5 wiring module exists", () => {
    const findings = checkRp5WiringModule(CTX);
    expect(findings, fmt(findings)).toEqual([]);
  });
});
