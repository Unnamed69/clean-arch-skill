"""`ContainerBuilder.wire()` — the ONLY function that imports both `app.infrastructure` and
`app.interfaces.http.handlers` (CA-15). It is a plain `def`: no `await`, no socket opened, no
network call, so the object graph's own shape can be built and asserted on in a test with no live
dependency (`tests/unit/test_container.py`).

Every provider construction goes through a factory kwarg so tests can substitute a recorder
without monkeypatching a module-level name (CA-05's constructor-injection idiom, applied to the
composition root itself).
"""

from __future__ import annotations

from app.bootstrap.container import Container, Lifecycle
from app.infrastructure.providers.notifier.http_notifier_provider import HttpNotifierProvider
from app.infrastructure.providers.store.in_memory_store_provider import InMemoryStoreProvider
from app.infrastructure.repositories.notifier.http_notifier_repository import (
    HttpNotifierRepository,
)
from app.infrastructure.repositories.store.greeting_repository import GreetingRepository
from app.infrastructure.settings import Settings
from app.interfaces.http.handlers.greeting_handler import GreetingHandler
from app.interfaces.http.handlers.handler import Handler
from app.use_cases.greetings.create_greeting import CreateGreeting
from app.use_cases.greetings.policies.greeting_renderer import GreetingRenderer
from app.use_cases.ports.notifier import NoNotifier, Notifier


class ContainerBuilder:
    def __init__(
        self,
        settings: Settings,
        *,
        store_factory=InMemoryStoreProvider,
        notifier_factory=HttpNotifierProvider,
    ) -> None:
        self._settings = settings
        self._store_factory = store_factory
        self._notifier_factory = notifier_factory

    def wire(self) -> Container:
        """
        Example:
            >>> container_builder.wire()  # doctest: +SKIP
            <app.bootstrap.container.Container object at 0x...>
        """
        settings = self._settings

        # Boot order is close order reversed: each provider joins `providers` the instant it is
        # constructed, and nothing below opens it — `Container.start()` does that.
        providers: list[Lifecycle] = []

        store_provider = self._store_factory(settings)
        providers.append(store_provider)
        store = GreetingRepository(store_provider)

        notifier = self._notifier(settings, providers)
        renderer = GreetingRenderer(settings.greeting_max_name_length)
        create_greeting = CreateGreeting(store, notifier, renderer)

        handlers: list[Handler] = [GreetingHandler(create_greeting)]

        return Container(providers=providers, create_greeting=create_greeting, handlers=handlers)

    def _notifier(self, settings: Settings, providers: list[Lifecycle]) -> Notifier:
        """The ONE read of `notifications_enabled` in the whole process (CA-13). Off is not "no
        collaborator", it is `NoNotifier` — so `CreateGreeting` has no branch to take. On the
        enabled path the HTTP provider is constructed here and appended to `providers`; with the
        flag off it is never constructed, so the default template touches no network at all.

        Example:
            >>> container_builder._notifier(Settings(notifications_enabled=False), [])  # doctest: +SKIP
            NoNotifier()
        """
        if not settings.notifications_enabled:
            return NoNotifier()
        provider = self._notifier_factory(settings)
        providers.append(provider)
        return HttpNotifierRepository(provider)
