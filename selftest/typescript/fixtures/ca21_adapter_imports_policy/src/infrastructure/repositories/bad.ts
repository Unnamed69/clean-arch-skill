/**
 * CA-21: a repository importing an interactor/policy module directly, instead of asking for the
 * computed inputs as a named record through a port.
 */
import { CreateThing } from "../../use-cases/create-thing";

export class ThingRepository {
  constructor(private readonly policy: CreateThing) {}

  describe(): string {
    return this.policy.execute();
  }
}
