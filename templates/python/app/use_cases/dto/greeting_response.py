"""What the handler gets back (ring 2 `dto/`) — never the domain entity itself (CA-04)."""

from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class GreetingResponse:
    id: str
    message: str
    notified: bool
