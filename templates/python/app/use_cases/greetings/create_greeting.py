"""Interactor (ring 2, `use_cases/greetings/`): the one use case this template ships, in its own
feature folder, named verb-first (CA-23 interactor row); the pure policy it composes lives in
`greetings/policies/`. The ring's convention-based directory glob discovers both there the same
as at the use_cases root (`references/rules.md` Tripwire hygiene: a moved directory must not
silently leave a scanned ring).

CA-05: every collaborator — the store port, the notifier port, the `GreetingRenderer` policy —
arrives through the constructor; the composition root builds all three. CA-04: it reaches the
outside world only through `GreetingStore`/`Notifier`, both declared in `use_cases/ports/`, and
maps the domain `Greeting` to the `GreetingResponse` DTO before returning.
"""

from __future__ import annotations

from app.domain.entities.greeting import Greeting
from app.use_cases.dto.greeting_response import GreetingResponse
from app.use_cases.greetings.policies.greeting_renderer import GreetingRenderer
from app.use_cases.ports.greeting_store import GreetingStore
from app.use_cases.ports.notifier import Notifier
from app.utils.identifiers import new_id


class CreateGreeting:
    def __init__(self, store: GreetingStore, notifier: Notifier, renderer: GreetingRenderer) -> None:
        self._store = store
        self._notifier = notifier
        self._renderer = renderer

    async def execute(self, name: str) -> GreetingResponse:
        """
        Example:
            >>> await create_greeting.execute("Ada")  # doctest: +SKIP
            GreetingResponse(id='0c7d2f4e9b1a4c3d8e6f5a2b1c0d9e8f', message='Hello, Ada!', notified=False)
        """
        message = self._renderer.render(name)
        greeting = Greeting(id=new_id(), name=name, message=message)
        stored = await self._store.save(greeting)
        result = await self._notifier.notify(stored)
        return GreetingResponse(id=stored.id, message=stored.message, notified=result.delivered)
