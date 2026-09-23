/**
 * Interactor (ring 2): the one use case this template ships.
 *
 * CA-05: every collaborator — the store port, the notifier port, the domain rule — arrives
 * through the constructor; the composition root builds all three. CA-04: it reaches the outside
 * world only through `GreetingStore`/`Notifier`, both declared in `use-cases/ports/`, and maps
 * the domain `Greeting` to the `GreetingResponse` DTO before returning.
 */
import type { Greeting } from "../domain/entities/greeting";
import { GreetingPolicy } from "../domain/rules/greeting-policy";
import type { GreetingResponse } from "./dto/greeting-response";
import type { GreetingStore } from "./ports/greeting-store";
import type { Notifier } from "./ports/notifier";
import { newId } from "../utils/identifiers";

export class CreateGreeting {
  constructor(
    private readonly store: GreetingStore,
    private readonly notifier: Notifier,
    private readonly policy: GreetingPolicy,
  ) {}

  async execute(name: string): Promise<GreetingResponse> {
    const message = this.policy.render(name);
    const greeting: Greeting = { id: newId(), name, message };
    const stored = await this.store.save(greeting);
    const result = await this.notifier.notify(stored);
    return { id: stored.id, message: stored.message, notified: result.delivered };
  }
}
