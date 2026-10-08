"""Provider (ring 3): owns an `httpx.AsyncClient` and is the sole reader of `notifier_url`
(CA-07, CA-08). Only constructed when `Settings.notifications_enabled` is true — see
`ContainerBuilder._notifier` — so the default template boots and runs its gate with no live
service and no network access at all.

`client` is `None` until `open()` runs; `infrastructure/` is exempt from CA-13's
no-nullable-collaborator rule (an adapter's own injectable seam over a surface it does not own).
"""

from __future__ import annotations

from typing import Any

import httpx

from app.infrastructure.settings import Settings


class HttpNotifierProvider:
    def __init__(
        self,
        settings: Settings,
        *,
        client_factory: type[httpx.AsyncClient] = httpx.AsyncClient,
    ) -> None:
        self._base_url = settings.notifier_url
        self._client_factory = client_factory
        self._client: httpx.AsyncClient | None = None

    async def open(self) -> None:
        """
        Example:
            >>> await http_notifier_provider.open()  # doctest: +SKIP
        """
        self._client = self._client_factory(base_url=self._base_url, timeout=5.0)

    async def aclose(self) -> None:
        """
        Example:
            >>> await http_notifier_provider.aclose()  # doctest: +SKIP
        """
        if self._client is not None:
            await self._client.aclose()
            self._client = None

    async def post_notification(self, payload: dict[str, Any]) -> httpx.Response:
        """
        Example:
            >>> await http_notifier_provider.post_notification(  # doctest: +SKIP
            ...     {"id": "0c7d2f4e9b1a4c3d8e6f5a2b1c0d9e8f", "message": "Hello, Ada!"}
            ... )
            <Response [200 OK]>
        """
        assert self._client is not None, "post_notification called before open()"
        return await self._client.post("/notifications", json=payload)
