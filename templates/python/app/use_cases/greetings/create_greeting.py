"""Interactor (ring 2, `use_cases/greetings/`): the one use case this template ships, in its own
feature folder — the ring's convention-based directory glob discovers it there the same as it
would at the use_cases root (`references/rules.md` Tripwire hygiene: a moved directory must not
silently leave a scanned ring).

CA-05: every collaborator — the store port, the notifier port, the pipeline policy — arrives
through the constructor; the composition root builds all three. CA-04: it reaches the outside
world only through `GreetingStore`/`Notifier`, both declared in `use_cases/ports/`, and maps the
domain `Greeting` to the `GreetingResponse` DTO before returning.
"""

from __future__ import annotations

from app.domain.entities.greeting import Greeting
from app.use_cases.dto.greeting_response import GreetingResponse
from app.use_cases.greetings.greeting_policy import GreetingPolicy
from app.use_cases.ports.greeting_store import GreetingStore
from app.use_cases.ports.notifier import Notifier
from app.utils.identifiers import new_id


class CreateGreeting:
    def __init__(self, store: GreetingStore, notifier: Notifier, policy: GreetingPolicy) -> None:
        self._store = store
        self._notifier = notifier
        self._policy = policy

    async def execute(self, name: str) -> GreetingResponse:
        message = self._policy.render(name)
        greeting = Greeting(id=new_id(), name=name, message=message)
        stored = await self._store.save(greeting)
        result = await self._notifier.notify(stored)
        return GreetingResponse(id=stored.id, message=stored.message, notified=result.delivered)
