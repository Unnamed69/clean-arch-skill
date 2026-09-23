/** A tiny vibe-coded module: no ring directories at all, several smells at once. */

export class Database {}

export class Thing {
  db: Database;

  constructor() {
    this.db = new Database(); // constructor instantiates its own collaborator (CA-05 shape)
  }

  run(): void {
    while (true) {
      // unbounded scheduling loop outside any driver (CA-17 shape)
    }
  }

  status(): string {
    return (this as any).mode ?? "unknown"; // cast-and-hedge reflective read (CA-12 shape)
  }
}

function fetchConfig(): string | undefined {
  // module-level function reading env directly (CA-06 + CA-08 shape)
  return process.env.SERVICE_URL;
}

try {
  require("optional_speedup"); // staged-delivery import guard (CA-10 shape)
} catch {
  // ignore
}

void fetchConfig;
