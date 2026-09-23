/**
 * Proves CA-15's two behaviour claims: `wire()` builds the whole graph with no live dependency,
 * and a failed `start()` closes every provider it already opened.
 */
import { describe, expect, it } from "vitest";
import { ContainerBuilder } from "../../src/bootstrap/container-builder";
import { Env } from "../../src/infrastructure/env";
import { HttpNotifierProvider } from "../../src/infrastructure/providers/notifier/http-notifier-provider";
import { InMemoryStoreProvider } from "../../src/infrastructure/providers/store/in-memory-store-provider";

class RecordingStoreProvider extends InMemoryStoreProvider {
  constructor(
    env: Env,
    private readonly log: string[],
  ) {
    super(env);
  }

  override async open(): Promise<void> {
    this.log.push("open:store");
  }

  override async close(): Promise<void> {
    this.log.push("close:store");
  }
}

class FailingNotifierProvider extends HttpNotifierProvider {
  constructor(
    env: Env,
    private readonly log: string[],
  ) {
    super(env);
  }

  override async open(): Promise<void> {
    throw new Error("notifier failed to open");
  }

  override async close(): Promise<void> {
    this.log.push("close:notifier");
  }
}

describe("ContainerBuilder", () => {
  it("wires the graph with no live dependency", () => {
    const env = new Env({ NOTIFICATIONS_ENABLED: "false" });

    const container = new ContainerBuilder(env).wire();

    expect(container.createGreeting).toBeDefined();
    expect(container.handlers).toHaveLength(1);
  });

  it("closes every provider a failed start already opened", async () => {
    const log: string[] = [];
    const env = new Env({ NOTIFICATIONS_ENABLED: "true" });
    const builder = new ContainerBuilder(env, {
      storeFactory: (e) => new RecordingStoreProvider(e, log),
      notifierFactory: (e) => new FailingNotifierProvider(e, log),
    });
    const container = builder.wire();

    await expect(container.start()).rejects.toThrow("notifier failed to open");
    await container.close();

    // `providers` already held BOTH providers before start() ran (wire() pushes each the
    // instant it is constructed) — so close() walks both in reverse, even though the notifier's
    // own open() never completed. That is what makes every provider's close() need to be safe
    // to call whether or not open() ran; the store's close proves the resource that WAS opened
    // is not leaked.
    expect(log).toEqual(["open:store", "close:notifier", "close:store"]);
  });
});
