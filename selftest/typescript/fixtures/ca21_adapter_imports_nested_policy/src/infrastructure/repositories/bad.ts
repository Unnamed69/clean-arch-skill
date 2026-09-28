/**
 * CA-21: a repository importing a NESTED policy module (`use-cases/<feature>/policies/`) directly —
 * proves the check still fires two levels below the feature folder.
 */
import { ThingRenderer } from "../../use-cases/things/policies/thing-renderer";

export class ThingRepository {
  constructor(private readonly renderer: ThingRenderer) {}

  describe(): string {
    return this.renderer.render("x");
  }
}
