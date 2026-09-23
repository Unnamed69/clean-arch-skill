"""Domain rule (ring 1): a class whose only collaborators are its own tunables.

CA-05: a rule class with no collaborators still takes its tunables through the constructor
(never a bare module constant), so a caller can vary them without editing this file — here,
`max_name_length` — with a default so most callers need not think about it.
"""

from __future__ import annotations


class GreetingPolicy:
    def __init__(self, max_name_length: int = 80) -> None:
        self._max_name_length = max_name_length

    def render(self, name: str) -> str:
        """The message for a validated name. Raises ValueError on an empty or over-long name —
        the interactor lets it propagate; this rule does not know about transports or status
        codes (CA-02: framework-free core)."""
        cleaned = name.strip()
        if not cleaned:
            raise ValueError("name must not be empty")
        if len(cleaned) > self._max_name_length:
            raise ValueError(f"name longer than {self._max_name_length} characters")
        return f"Hello, {cleaned}!"
