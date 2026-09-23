import { OkPort } from "../use-cases/ports/ok-port";

export class BadHandler {
  constructor(private readonly port: OkPort) {}
}
