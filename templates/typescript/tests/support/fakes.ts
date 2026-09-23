/**
 * In-memory fakes, one per port — what CA-19 exists to keep in sync with the constructors they
 * call (see `tests/architecture/architecture.test.ts` — the compiler covers CA-19 here because
 * `tsconfig.json` includes `tests/`, so a signature drift is a `typecheck` failure, not a silent
 * gap).
 */
import type { Greeting } from "../../src/domain/entities/greeting";
import type { GreetingStore, StoredGreeting } from "../../src/use-cases/ports/greeting-store";
import type { NotificationResult, Notifier } from "../../src/use-cases/ports/notifier";

export class FakeGreetingStore implements GreetingStore {
  readonly rows = new Map<string, StoredGreeting>();

  async save(greeting: Greeting): Promise<StoredGreeting> {
    const stored: StoredGreeting = { id: greeting.id, name: greeting.name, message: greeting.message };
    this.rows.set(stored.id, stored);
    return stored;
  }

  async get(greetingId: string): Promise<StoredGreeting | undefined> {
    return this.rows.get(greetingId);
  }
}

export class FakeNotifier implements Notifier {
  constructor(private readonly delivered = true) {}

  async notify(_greeting: StoredGreeting): Promise<NotificationResult> {
    return { delivered: this.delivered, detail: "fake" };
  }
}
