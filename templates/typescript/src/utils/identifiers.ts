/**
 * Ring 0: no project imports, generic, one category per file (CA-03).
 *
 * Free functions are legal HERE ONLY (CA-06's one exemption besides the entry point) — nothing
 * below is a class because nothing here holds state or needs a collaborator.
 */
import { randomUUID } from "node:crypto";

/**
 * A fresh opaque identifier. No entropy source is injected: this is a pure Node built-in call,
 * not a collaborator — a component that needs a REPLACEABLE id source takes one as a
 * constructor parameter instead of calling this directly (CA-05's value-vs-collaborator line).
 */
export function newId(): string {
  return randomUUID();
}
