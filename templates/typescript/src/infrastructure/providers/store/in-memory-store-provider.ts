/**
 * Provider (ring 3): owns the greeting store's lifecycle and is the sole reader of
 * `storeCapacity` (CA-07, CA-08). In-memory on purpose — the template must run with no live
 * service; swap this for a real database provider without touching `GreetingRepository` or any
 * inner ring.
 */
import type { Env } from "../../env";

export class InMemoryStoreProvider {
  private readonly capacity: number;
  private readonly rows = new Map<string, { name: string; message: string }>();

  constructor(env: Env) {
    this.capacity = env.storeCapacity;
  }

  /** No socket to open; the lifecycle pair still exists so `Container` can treat every provider
   * identically (a no-op `open()` is legal per CA-05's Fix). */
  async open(): Promise<void> {
    return undefined;
  }

  async close(): Promise<void> {
    this.rows.clear();
  }

  insert(greetingId: string, name: string, message: string): void {
    if (this.rows.size >= this.capacity) {
      throw new Error(`store at capacity (${this.capacity})`);
    }
    this.rows.set(greetingId, { name, message });
  }

  fetch(greetingId: string): { name: string; message: string } | undefined {
    return this.rows.get(greetingId);
  }
}
