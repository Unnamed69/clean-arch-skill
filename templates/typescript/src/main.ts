/**
 * Entry point: load settings once, hand them to `Server`, run.
 *
 * `main` is the one free function CA-06 allow-lists outside `src/utils/` by name — the entry
 * point has no constructor to sit on.
 */
import { Env } from "./infrastructure/env";
import { ContainerBuilder } from "./bootstrap/container-builder";
import { Server } from "./bootstrap/server";

export function main(): void {
  const env = new Env();
  new Server(env, new ContainerBuilder(env)).run();
}

main();
