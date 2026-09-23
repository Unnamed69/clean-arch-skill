/**
 * The common shape every route-owning class exposes. An interface needs no constructor of its
 * own — declarative under CA-05.
 */
import type { FastifyInstance } from "fastify";

export interface Handler {
  register(app: FastifyInstance): void;
}
