"""Repository (ring 3): implements `GreetingStore` over `InMemoryStoreProvider`. Imports no
settings and no third-party driver directly (CA-07) — everything it needs came in through the
provider.
"""

from __future__ import annotations

from app.domain.entities.greeting import Greeting
from app.infrastructure.providers.store.in_memory_store_provider import InMemoryStoreProvider
from app.use_cases.ports.greeting_store import StoredGreeting


class GreetingRepository:
    def __init__(self, store: InMemoryStoreProvider) -> None:
        self._store = store

    async def save(self, greeting: Greeting) -> StoredGreeting:
        self._store.insert(greeting.id, greeting.name, greeting.message)
        return StoredGreeting(id=greeting.id, name=greeting.name, message=greeting.message)

    async def get(self, greeting_id: str) -> StoredGreeting | None:
        row = self._store.fetch(greeting_id)
        if row is None:
            return None
        name, message = row
        return StoredGreeting(id=greeting_id, name=name, message=message)
