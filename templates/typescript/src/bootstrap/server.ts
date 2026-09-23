/**
 * `Server` — builds the Fastify app from a `Container` and runs it.
 *
 * Boot is two phases (CA-15): `ContainerBuilder.wire()` constructs the graph — a plain method
 * that touches no socket — and then `container.start()` opens every provider. The container is
 * built BEFORE the Fastify instance exists, so there is no service locator: handler classes get
 * real use cases in their constructors, and `Server.buildApp` just mounts them.
 */
import Fastify, { type FastifyInstance } from "fastify";
import type { Container } from "./container";
import type { ContainerBuilder } from "./container-builder";
import type { Env } from "../infrastructure/env";

export class Server {
  constructor(
    private readonly env: Env,
    private readonly builder: ContainerBuilder,
  ) {}

  buildApp(container: Container): FastifyInstance {
    const app = Fastify({ logger: { level: this.env.logLevel } });
    for (const handler of container.handlers) {
      handler.register(app);
    }
    return app;
  }

  async serve(): Promise<void> {
    const container = this.builder.wire();
    try {
      await container.start();
      const app = this.buildApp(container);
      const closeApp = async (): Promise<void> => {
        await app.close();
        await container.close();
      };
      process.once("SIGTERM", () => void closeApp());
      process.once("SIGINT", () => void closeApp());
      await app.listen({ host: "0.0.0.0", port: this.env.port });
    } catch (err) {
      await container.close();
      throw err;
    }
  }

  run(): void {
    this.serve().catch((err: unknown) => {
      // eslint-disable-next-line no-console
      console.error(err);
      process.exitCode = 1;
    });
  }
}
