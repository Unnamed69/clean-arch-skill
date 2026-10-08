"""Provider (ring 3): owns the greeting store's lifecycle and is the sole reader of
`store_capacity` (CA-07, CA-08). In-memory on purpose — the template must run with no live
service; swap this for a real database provider without touching `GreetingRepository` or any
inner ring.
"""

from __future__ import annotations

from app.infrastructure.settings import Settings


class InMemoryStoreProvider:
    def __init__(self, settings: Settings) -> None:
        self._capacity = settings.store_capacity
        self._rows: dict[str, tuple[str, str]] = {}

    async def open(self) -> None:
        """No socket to open; the lifecycle pair still exists so `Container` can treat every
        provider identically (a no-op `open()` is legal per CA-05's Fix).

        Example:
            >>> await in_memory_store_provider.open()  # doctest: +SKIP
        """
        return None

    async def aclose(self) -> None:
        """
        Example:
            >>> await in_memory_store_provider.aclose()  # doctest: +SKIP
        """
        self._rows.clear()

    def insert(self, greeting_id: str, name: str, message: str) -> None:
        """
        Example:
            >>> in_memory_store_provider.insert(  # doctest: +SKIP
            ...     "0c7d2f4e9b1a4c3d8e6f5a2b1c0d9e8f", "Ada", "Hello, Ada!"
            ... )
        """
        if len(self._rows) >= self._capacity:
            raise RuntimeError(f"store at capacity ({self._capacity})")
        self._rows[greeting_id] = (name, message)

    def fetch(self, greeting_id: str) -> tuple[str, str] | None:
        """
        Example:
            >>> in_memory_store_provider.fetch("0c7d2f4e9b1a4c3d8e6f5a2b1c0d9e8f")  # doctest: +SKIP
            ('Ada', 'Hello, Ada!')
        """
        return self._rows.get(greeting_id)
