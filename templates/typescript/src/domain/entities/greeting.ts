/**
 * Domain entity (ring 1): pure data, no behaviour worth a method yet.
 *
 * TS idiom (lang/typescript.md): a named immutable record is a `readonly` interface, never a
 * class — nothing to inject into a thing with no collaborators, and no CA-05 question to ask.
 */
export interface Greeting {
  readonly id: string;
  readonly name: string;
  readonly message: string;
}
