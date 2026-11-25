"""Domain entity (ring 1): the record. No invariant yet; when one appears (a rule true of this data
wherever it is used), it is a method on this dataclass, never a use-case policy (CA-20).

A frozen, slotted dataclass is declarative under CA-05 — nothing to inject into a thing with no
collaborators.
"""

from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Greeting:
    id: str
    name: str
    message: str
