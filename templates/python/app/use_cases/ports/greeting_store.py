"""Port (ring 2): where a greeting is persisted. The port owns the record crossing it (CA-04,
CA-11) — `StoredGreeting`, not the domain `Greeting` (a use case returns DTOs/port records to its
caller, never leaks the entity's constructor across a boundary it does not own) and never a bare
tuple.

Implemented by `app/infrastructure/repositories/store/greeting_repository.py` over
`app/infrastructure/providers/store/in_memory_store_provider.py`.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Protocol

from app.domain.entities.greeting import Greeting


@dataclass(frozen=True, slots=True)
class StoredGreeting:
    id: str
    name: str
    message: str


class GreetingStore(Protocol):
    async def save(self, greeting: Greeting) -> StoredGreeting: ...

    async def get(self, greeting_id: str) -> StoredGreeting | None:
        """A nullable RETURN value on a regular method — legal under CA-13, which scopes the
        no-nullable-collaborators rule to constructor parameters only."""
        ...
