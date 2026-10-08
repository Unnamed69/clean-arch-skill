"""Repository (ring 3): implements `Notifier` over `HttpNotifierProvider`. Maps the transport
response to the named `NotificationResult` (CA-11) — no bare bool crosses the port."""

from __future__ import annotations

from app.infrastructure.providers.notifier.http_notifier_provider import HttpNotifierProvider
from app.use_cases.ports.greeting_store import StoredGreeting
from app.use_cases.ports.notifier import NotificationResult


class HttpNotifierRepository:
    def __init__(self, provider: HttpNotifierProvider) -> None:
        self._provider = provider

    async def notify(self, greeting: StoredGreeting) -> NotificationResult:
        """
        Example:
            >>> await http_notifier_repository.notify(  # doctest: +SKIP
            ...     StoredGreeting(id="0c7d2f4e9b1a4c3d8e6f5a2b1c0d9e8f", name="Ada", message="Hello, Ada!")
            ... )
            NotificationResult(delivered=True, detail='status=200')
        """
        response = await self._provider.post_notification({"id": greeting.id, "message": greeting.message})
        return NotificationResult(
            delivered=response.status_code < 300, detail=f"status={response.status_code}"
        )
