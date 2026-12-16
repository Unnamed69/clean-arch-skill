/**
 * CA-18 scope: only a folder that can run SQL is judged. Every file of a folder in which some
 * file imports a library that runs SQL text (`Config.sqlDriverImports`) or a file under a
 * generated dir fails on a literal that starts with SQL; the same literal in a folder that
 * imports neither passes.
 */
import { spawnSync } from "node:child_process";
import * as fs from "node:fs";
import * as os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  checkCA18,
  createCtx,
  defaultConfig,
  loadTypeScript,
  type Config,
} from "../../templates/typescript/tests/architecture/arch-checks.ts";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ARCH_CHECKS_PATH = path.resolve(HERE, "..", "..", "templates", "typescript", "tests", "architecture", "arch-checks.ts");
const FIXTURES = path.join(HERE, "fixtures");
const TS_MODULE = await loadTypeScript(HERE);

// One literal per line, lines 3 to 6 of a file built by `source`: three statements, and prose
// that only starts with an SQL word.
const LITERALS = `export const statement = "UPDATE ticket_link SET state = 1";
export const query = "select 1";
export const cte = \`with x as (select 1) select 1\`;
export const message = "update the ticket failed";
`;
const EVERY = [3, 4, 5, 6];
const STATEMENTS = "src/infrastructure/providers/statements.ts";
const GENERATED = "export class Queries {}\n";

const source = (importLine: string): string => `${importLine}\n\n${LITERALS}`;

const config = (overrides: Partial<Config> = {}): Config => ({
  ...defaultConfig(),
  queriesDir: "queries",
  generatedDirs: ["infrastructure/sqlc"],
  ...overrides,
});

function repo(files: Record<string, string>): string {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "ca18-scope-"));
  fs.cpSync(path.join(FIXTURES, "clean_ok"), root, { recursive: true });
  const all = {
    "src/infrastructure/sqlc/queries.ts": GENERATED,
    "src/infrastructure/sqlc/models/index.ts": GENERATED,
    "src/infrastructure/sqlcx/queries.ts": GENERATED,
    ...files,
  };
  for (const [rel, text] of Object.entries(all)) {
    const file = path.join(root, rel);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, text);
  }
  return root;
}

function lines(root: string, cfg: Config): number[] {
  const findings = checkCA18(createCtx(TS_MODULE, root, cfg));
  expect(findings).not.toBeNull();
  expect((findings ?? []).every((f) => f.ruleId === "CA-18")).toBe(true);
  return (findings ?? []).map((f) => f.line).sort((a, b) => a - b);
}

describe("CA-18 judges only files that can run SQL", () => {
  const cases: Array<[string, string, number[]]> = [
    ["a driver", `import { Pool } from "pg";`, EVERY],
    ["a path under a driver", `import Client from "pg/lib/client";`, EVERY],
    ["a type-only import of a driver", `import type { Sql } from "postgres";`, EVERY],
    ["a side-effect import of a driver", `import "mysql2";`, EVERY],
    ["a scoped package", `import { PrismaClient } from "@prisma/client";`, EVERY],
    ["a node builtin driver", `import { DatabaseSync } from "node:sqlite";`, EVERY],
    ["a require of a driver", `import knex = require("knex");`, EVERY],
    ["the generated file", `import { Queries } from "../sqlc/queries";`, EVERY],
    ["a folder under the generated dir", `import { Queries } from "../sqlc/models";`, EVERY],
    ["no import", `export const value = 0;`, []],
    ["an import that is no driver", `import * as fs from "node:fs";`, []],
    ["a package that only starts like a driver", `import x from "pgx";`, []],
    ["a scoped package that only starts like a driver", `import x from "@prisma/clientx";`, []],
    ["a path that only ends like a driver", `import x from "vendor/pg";`, []],
    ["a folder that only starts like the generated dir", `import { Queries } from "../sqlcx/queries";`, []],
  ];
  for (const [name, importLine, want] of cases) {
    it(name, () => {
      expect(lines(repo({ [STATEMENTS]: source(importLine) }), config())).toEqual(want);
    });
  }

  it("the driver list comes from the config", () => {
    const root = repo({ [STATEMENTS]: source(`import { Session } from "warehouse-client/session";`) });
    expect(lines(root, config())).toEqual([]);
    expect(lines(root, config({ sqlDriverImports: ["warehouse-client"] }))).toEqual(EVERY);

    const withPg = repo({ [STATEMENTS]: source(`import { Pool } from "pg";`) });
    expect(lines(withPg, config({ sqlDriverImports: [] }))).toEqual([]);
  });

  it("every file of a folder that reaches the database is judged, and no other folder", () => {
    const sibling = "src/infrastructure/providers/postgres/statements.ts";
    const root = repo({
      "src/infrastructure/providers/postgres/pool.ts": `import { Pool } from "pg";\nexport class PoolProvider {\n  pool: Pool | null = null;\n}\n`,
      [sibling]: source(`export const value = 0;`),
      "src/infrastructure/providers/postgres/rows/statements.ts": source(`export const value = 0;`),
      "src/infrastructure/providers/mytool/codes.ts": source(`export const value = 0;`),
    });
    const findings = checkCA18(createCtx(TS_MODULE, root, config())) ?? [];
    expect(findings.map((f) => [f.path, f.line]).sort()).toEqual(EVERY.map((line) => [sibling, line]));
  });

  it("the driver list is read from the CLI config", () => {
    const root = repo({ [STATEMENTS]: source(`import { Session } from "warehouse-client/session";`) });
    const configFile = path.join(root, "arch.json");
    const run = (overrides: object): string => {
      fs.writeFileSync(configFile, JSON.stringify({ queriesDir: "queries", ...overrides }));
      const args = [ARCH_CHECKS_PATH, "--root", root, "--format", "json", "--config", configFile];
      return spawnSync(process.execPath, args, { encoding: "utf8" }).stdout;
    };
    expect(run({ sqlDriverImports: ["warehouse-client"] }).split('"CA-18"').length - 1).toBe(EVERY.length);
    expect(run({})).not.toContain('"CA-18"');
  });

  it("stays not applicable without a queries dir", () => {
    const root = repo({ [STATEMENTS]: source(`import { Pool } from "pg";`) });
    expect(checkCA18(createCtx(TS_MODULE, root, config({ queriesDir: null })))).toBeNull();
  });
});
