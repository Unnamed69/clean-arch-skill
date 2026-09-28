/**
 * `ContainerBuilder.wire()` — the ONLY function that imports both `infrastructure` and
 * `interfaces/http/handlers` (CA-15). It is a plain, non-async method: no `await`, no socket
 * opened, no network call, so the object graph's own shape can be built and asserted on in a
 * test with no live dependency (`tests/unit/container.test.ts`).
 *
 * Every provider construction goes through a factory param so tests can substitute a recorder
 * without monkeypatching a module import (CA-05's constructor-injection idiom, applied to the
 * composition root itself).
 */
import { GreetingRenderer } from "../use-cases/greetings/policies/greeting-renderer";
import type { Env } from "../infrastructure/env";
import { HttpNotifierProvider } from "../infrastructure/providers/notifier/http-notifier-provider";
import { InMemoryStoreProvider } from "../infrastructure/providers/store/in-memory-store-provider";
import { HttpNotifierRepository } from "../infrastructure/repositories/notifier/http-notifier-repository";
import { GreetingRepository } from "../infrastructure/repositories/store/greeting-repository";
import { GreetingHandler } from "../interfaces/http/handlers/greeting-handler";
import type { Handler } from "../interfaces/http/handlers/handler";
import { CreateGreeting } from "../use-cases/greetings/create-greeting";
import { NoNotifier } from "../use-cases/ports/notifier";
import type { Notifier } from "../use-cases/ports/notifier";
import { Container, type Lifecycle } from "./container";

export interface ContainerBuilderFactories {
  storeFactory?: (env: Env) => InMemoryStoreProvider;
  notifierFactory?: (env: Env) => HttpNotifierProvider;
}

export class ContainerBuilder {
  private readonly env: Env;
  private readonly storeFactory: (env: Env) => InMemoryStoreProvider;
  private readonly notifierFactory: (env: Env) => HttpNotifierProvider;

  constructor(env: Env, factories: ContainerBuilderFactories = {}) {
    this.env = env;
    this.storeFactory = factories.storeFactory ?? ((e) => new InMemoryStoreProvider(e));
    this.notifierFactory = factories.notifierFactory ?? ((e) => new HttpNotifierProvider(e));
  }

  wire(): Container {
    const env = this.env;

    // Boot order is close order reversed: each provider joins `providers` the instant it is
    // constructed, and nothing below opens it — `Container.start()` does that.
    const providers: Lifecycle[] = [];

    const storeProvider = this.storeFactory(env);
    providers.push(storeProvider);
    const store = new GreetingRepository(storeProvider);

    const notifier = this.buildNotifier(env, providers);
    const renderer = new GreetingRenderer(env.greetingMaxNameLength);
    const createGreeting = new CreateGreeting(store, notifier, renderer);

    const handlers: Handler[] = [new GreetingHandler(createGreeting)];

    return new Container({ providers, createGreeting, handlers });
  }

  /**
   * The ONE read of `notificationsEnabled` in the whole process (CA-13). Off is not "no
   * collaborator", it is `NoNotifier` — so `CreateGreeting` has no branch to take. On the
   * enabled path the HTTP provider is constructed here and pushed onto `providers`; with the
   * flag off it is never constructed, so the default template touches no network at all.
   */
  private buildNotifier(env: Env, providers: Lifecycle[]): Notifier {
    if (!env.notificationsEnabled) {
      return new NoNotifier();
    }
    const provider = this.notifierFactory(env);
    providers.push(provider);
    return new HttpNotifierRepository(provider);
  }
}
