/** A pure policy one level under a feature folder (`use-cases/<feature>/policies/`). */
export class ThingRenderer {
  render(name: string): string {
    return `thing ${name}`;
  }
}
