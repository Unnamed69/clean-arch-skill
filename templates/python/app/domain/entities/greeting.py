"""Domain entity (ring 1): pure data, no behaviour worth a method yet.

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
