/**
 * Repository (ring 3): implements `GreetingStore` over `InMemoryStoreProvider`. Imports no
 * settings and no third-party driver directly (CA-07) — everything it needs came in through the
 * provider.
 */
import type { Greeting } from "../../../domain/entities/greeting";
import type { GreetingStore, StoredGreeting } from "../../../use-cases/ports/greeting-store";
import type { InMemoryStoreProvider } from "../../providers/store/in-memory-store-provider";

export class GreetingRepository implements GreetingStore {
  constructor(private readonly store: InMemoryStoreProvider) {}

  async save(greeting: Greeting): Promise<StoredGreeting> {
    this.store.insert(greeting.id, greeting.name, greeting.message);
    return { id: greeting.id, name: greeting.name, message: greeting.message };
  }

  async get(greetingId: string): Promise<StoredGreeting | undefined> {
    const row = this.store.fetch(greetingId);
    if (!row) return undefined;
    return { id: greetingId, name: row.name, message: row.message };
  }
}
