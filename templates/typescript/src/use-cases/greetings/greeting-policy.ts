/**
 * Domain rule (ring 1): a class whose only collaborators are its own tunables.
 *
 * CA-05: a rule class with no injected collaborators still takes its tunables through the
 * constructor (never a bare module constant), so a caller can vary them without editing this
 * file — here, `maxNameLength` — with a default so most callers need not think about it.
 */
export class GreetingPolicy {
  private readonly maxNameLength: number;

  constructor(maxNameLength = 80) {
    this.maxNameLength = maxNameLength;
  }

  /**
   * The message for a validated name. Throws on an empty or over-long name — the interactor lets
   * it propagate; this rule does not know about transports or status codes (CA-02: framework-
   * free core).
   */
  render(name: string): string {
    const cleaned = name.trim();
    if (!cleaned) {
      throw new Error("name must not be empty");
    }
    if (cleaned.length > this.maxNameLength) {
      throw new Error(`name longer than ${this.maxNameLength} characters`);
    }
    return `Hello, ${cleaned}!`;
  }
}
