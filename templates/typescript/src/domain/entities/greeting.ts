/**
 * Domain entity (ring 1): the record. No invariant yet; when one appears (a rule true of this data
 * wherever it is used), it goes in THIS module as a value-object or rule class beside the record,
 * never in a use-case policy (CA-20; lang/typescript.md §Idiom mapping, "Entity behaviour").
 *
 * TS idiom: the record itself is a `readonly` interface, not a class — nothing to inject into a
 * thing with no collaborators, and no CA-05 question to ask.
 */
export interface Greeting {
  readonly id: string;
  readonly name: string;
  readonly message: string;
}
