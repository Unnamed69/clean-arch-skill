/**
 * Port (ring 2): where a greeting is persisted. The port owns the record crossing it (CA-04,
 * CA-11) — `StoredGreeting`, not the domain `Greeting` (a use case returns DTOs/port records to
 * its caller, never leaks the entity's shape across a boundary it does not own), and never a
 * bare tuple.
 *
 * Implemented by `src/infrastructure/repositories/store/greeting-repository.ts` over
 * `src/infrastructure/providers/store/in-memory-store-provider.ts`.
 */
import type { Greeting } from "../../domain/entities/greeting";

export interface StoredGreeting {
  readonly id: string;
  readonly name: string;
  readonly message: string;
}

export interface GreetingStore {
  save(greeting: Greeting): Promise<StoredGreeting>;
  /**
   * A nullable RETURN value on a regular method — legal under CA-13, which scopes the
   * no-nullable-collaborators rule to constructor parameters only.
   */
  get(greetingId: string): Promise<StoredGreeting | undefined>;
}
