/**
 * Thin vitest wrapper over `docs-check.ts`: one test per docs check, so `npm test` keeps the
 * knowledge base complete, linked and fresh. Not an architecture rule (no CA id).
 * A project declares its generated docs in `defaultConfig().generators` (its own copy).
 */
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { DOCS_CHECKS, defaultConfig, formatReport } from "./docs-check.ts";

const PROJECT_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
const CONFIG = defaultConfig();

describe("docs", () => {
  for (const [name, check] of Object.entries(DOCS_CHECKS)) {
    it(`docs ${name}`, () => {
      const findings = check(PROJECT_ROOT, CONFIG);
      expect(findings, formatReport(findings)).toEqual([]);
    });
  }
});
