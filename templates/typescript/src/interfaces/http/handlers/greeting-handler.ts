/**
 * POST /greetings — the one route this template ships.
 *
 * CA-16: the constructor takes the INTERACTOR (`CreateGreeting`), never a port — the handler has
 * no type from `use-cases/ports` in its signature, only the transport-facing request schema
 * declared right here (a zod schema is declarative, same standing as `BaseModel` in the Python
 * kit's Fastapi handler).
 */
import type { FastifyInstance } from "fastify";
import { z } from "zod";
import type { CreateGreeting } from "../../../use-cases/greetings/create-greeting";
import type { Handler } from "./handler";

const createGreetingRequest = z.object({ name: z.string() });

export class GreetingHandler implements Handler {
  constructor(private readonly createGreeting: CreateGreeting) {}

  register(app: FastifyInstance): void {
    app.post("/greetings", async (request, reply) => {
      const body = createGreetingRequest.parse(request.body);
      const response = await this.createGreeting.execute(body.name);
      return reply.send(response);
    });
  }
}
