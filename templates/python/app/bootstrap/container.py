"""Composition root, phase-two object (ring 4): the runtime bag `ContainerBuilder.wire()`
assembles, and the owner of the two-phase lifecycle (CA-15).

`Lifecycle` is the only thing `Container` needs from a provider — both halves, so "everything in
`providers` is openable AND closable" is a type fact, not a convention.
"""

from __future__ import annotations

from collections.abc import Sequence
from typing import Protocol

from app.interfaces.http.handlers.handler import Handler
from app.use_cases.greetings.create_greeting import CreateGreeting


class Lifecycle(Protocol):
    async def open(self) -> None:
        """
        Example:
            >>> await lifecycle.open()  # doctest: +SKIP
        """
        ...

    async def aclose(self) -> None:
        """
        Example:
            >>> await lifecycle.aclose()  # doctest: +SKIP
        """
        ...


class Container:
    def __init__(
        self,
        *,
        providers: Sequence[Lifecycle],
        create_greeting: CreateGreeting,
        handlers: list[Handler],
    ) -> None:
        self.providers = tuple(providers)  # boot order; start() walks it, aclose() reverses it
        self.create_greeting = create_greeting
        self.handlers = handlers
        self._closed = False

    async def start(self) -> None:
        """Phase two of the boot (CA-15): open every provider in boot order. Nothing here is
        caught — a provider that cannot open must exit the process with a visible traceback, and
        the caller's `finally` closes whatever this got open before it raised (that is the whole
        reason opening lives on `Container` and not on `ContainerBuilder`).

        Example:
            >>> await container.start()  # doctest: +SKIP
        """
        for provider in self.providers:
            await provider.open()

    async def aclose(self) -> None:
        """Reverse of boot order, providers only. Idempotent: `Server` closes the container from
        both the ASGI lifespan and `serve()`'s `finally`, and a second call must be a no-op.

        Example:
            >>> await container.aclose()  # doctest: +SKIP
        """
        if self._closed:
            return
        self._closed = True
        for provider in reversed(self.providers):
            await provider.aclose()
