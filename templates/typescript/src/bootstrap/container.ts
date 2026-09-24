/**
 * Composition root, phase-two object (ring 4): the runtime bag `ContainerBuilder.wire()`
 * assembles, and the owner of the two-phase lifecycle (CA-15).
 *
 * `Lifecycle` is the only thing `Container` needs from a provider — both halves, so "everything
 * in `providers/` is openable AND closable" is a type fact, not a convention.
 */
import type { Handler } from "../interfaces/http/handlers/handler";
import type { CreateGreeting } from "../use-cases/greetings/create-greeting";

export interface Lifecycle {
  open(): Promise<void>;
  close(): Promise<void>;
}

export interface ContainerDeps {
  readonly providers: readonly Lifecycle[];
  readonly createGreeting: CreateGreeting;
  readonly handlers: readonly Handler[];
}

export class Container {
  readonly createGreeting: CreateGreeting;
  readonly handlers: readonly Handler[];
  private readonly providers: readonly Lifecycle[];
  private closed = false;

  constructor(deps: ContainerDeps) {
    this.providers = deps.providers; // boot order; start() walks it, close() reverses it
    this.createGreeting = deps.createGreeting;
    this.handlers = deps.handlers;
  }

  /**
   * Phase two of the boot (CA-15): open every provider in boot order. Nothing here is caught —
   * a provider that cannot open must exit the process with a visible stack trace, and the
   * caller's `finally` closes whatever this got open before it threw (that is the whole reason
   * opening lives on `Container` and not on `ContainerBuilder`).
   */
  async start(): Promise<void> {
    for (const provider of this.providers) {
      await provider.open();
    }
  }

  /**
   * Reverse of boot order, providers only. Idempotent: `Server` closes the container from both
   * a shutdown signal handler and its own `finally`, and a second call must be a no-op.
   */
  async close(): Promise<void> {
    if (this.closed) return;
    this.closed = true;
    for (const provider of [...this.providers].reverse()) {
      await provider.close();
    }
  }
}
