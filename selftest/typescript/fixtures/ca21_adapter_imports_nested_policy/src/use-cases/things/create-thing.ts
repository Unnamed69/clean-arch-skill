/** An interactor/policy module — the shape a repository may never import directly (CA-21). */
export class CreateThing {
  execute(): string {
    return "thing";
  }
}
