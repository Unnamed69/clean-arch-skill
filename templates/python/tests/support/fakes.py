"""In-memory fakes, one per port — what CA-19 exists to keep in sync with the constructors they
call. Both are `@dataclass`, hence declarative under CA-05 even though their methods do "I/O"
against an in-process dict; the class as a whole needs no injected collaborator.
"""

from __future__ import annotations

from dataclasses import dataclass, field

from app.domain.entities.greeting import Greeting
from app.use_cases.ports.greeting_store import GreetingStore, StoredGreeting
from app.use_cases.ports.notifier import NotificationResult, Notifier


@dataclass
class FakeGreetingStore(GreetingStore):
    rows: dict[str, StoredGreeting] = field(default_factory=dict)

    async def save(self, greeting: Greeting) -> StoredGreeting:
        stored = StoredGreeting(id=greeting.id, name=greeting.name, message=greeting.message)
        self.rows[stored.id] = stored
        return stored

    async def get(self, greeting_id: str) -> StoredGreeting | None:
        return self.rows.get(greeting_id)


@dataclass
class FakeNotifier(Notifier):
    delivered: bool = True

    async def notify(self, greeting: StoredGreeting) -> NotificationResult:
        return NotificationResult(delivered=self.delivered, detail="fake")
