/**
 * Interactor (ring 2): the one use case this template ships. Interactors sit directly in
 * `use-cases/<feature>/` and are named verb-first (`<Verb><Object>`); the pure policies they
 * compose live one level down in `policies/` (CA-23).
 *
 * CA-05: every collaborator — the store port, the notifier port, the renderer policy — arrives
 * through the constructor; the composition root builds all three. CA-04: it reaches the outside
 * world only through `GreetingStore`/`Notifier`, both declared in `use-cases/ports/`, and maps
 * the domain `Greeting` to the `GreetingResponse` DTO before returning.
 */
import type { Greeting } from "../../domain/entities/greeting";
import { GreetingRenderer } from "./policies/greeting-renderer";
import type { GreetingResponse } from "../dto/greeting-response";
import type { GreetingStore } from "../ports/greeting-store";
import type { Notifier } from "../ports/notifier";
import { newId } from "../../utils/identifiers";

export class CreateGreeting {
  constructor(
    private readonly store: GreetingStore,
    private readonly notifier: Notifier,
    private readonly renderer: GreetingRenderer,
  ) {}

  async execute(name: string): Promise<GreetingResponse> {
    const message = this.renderer.render(name);
    const greeting: Greeting = { id: newId(), name, message };
    const stored = await this.store.save(greeting);
    const result = await this.notifier.notify(stored);
    return { id: stored.id, message: stored.message, notified: result.delivered };
  }
}
