"""Port (ring 2): a switchable feature (send a notification after a greeting is created) — plus
its Null Object.

CA-13: a use case may not carry `notifier: Notifier | None` and branch on it. The one flag read
(`Settings.notifications_enabled`) lives in `ContainerBuilder._notifier`, which hands over either
`HttpNotifierRepository` or `NoNotifier` — every caller sees a `Notifier` and nothing else.

`NotificationResult` is a named record (CA-11): `notify` never returns a bare bool/tuple, so
"delivered" and "why" cannot be swapped past each other silently.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Protocol

from app.use_cases.ports.greeting_store import StoredGreeting


@dataclass(frozen=True, slots=True)
class NotificationResult:
    delivered: bool
    detail: str


class Notifier(Protocol):
    async def notify(self, greeting: StoredGreeting) -> NotificationResult: ...


@dataclass(frozen=True)
class NoNotifier:
    """The flag-off path. Zero fields: nothing to inject into a thing that does nothing, so it
    stays declarative under CA-05 same as its Protocol's other implementations."""

    NOT_CONFIGURED = "notifications disabled"

    async def notify(self, greeting: StoredGreeting) -> NotificationResult:
        return NotificationResult(delivered=False, detail=self.NOT_CONFIGURED)
