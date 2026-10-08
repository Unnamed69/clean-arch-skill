"""`Server` — builds the FastAPI app from a `Container` and runs it under uvicorn.

Boot is two phases (CA-15): `ContainerBuilder.wire()` constructs the graph — a plain `def` that
touches no socket — and then `container.start()` opens every provider. The container is built
BEFORE the ASGI app exists, so there is no module-level `app` and no service locator: handler
classes get real use cases in their constructors, and `Server.build_app` just mounts them.
"""

from __future__ import annotations

import asyncio
import logging
from collections.abc import AsyncIterator, Callable
from contextlib import asynccontextmanager
from functools import partial

import uvicorn
from fastapi import FastAPI

from app.bootstrap.container import Container
from app.bootstrap.container_builder import ContainerBuilder
from app.infrastructure.settings import Settings

log = logging.getLogger("app")


class Server:
    HOST = "0.0.0.0"

    def __init__(
        self,
        settings: Settings,
        builder: ContainerBuilder,
        *,
        uvicorn_server_factory: Callable[[uvicorn.Config], uvicorn.Server] = uvicorn.Server,
    ) -> None:
        self._settings = settings
        self._builder = builder
        self._uvicorn_server_factory = uvicorn_server_factory

    def build_app(self, container: Container) -> FastAPI:
        """
        Example:
            >>> server.build_app(container)  # doctest: +SKIP
            <fastapi.applications.FastAPI object at 0x...>
        """
        app = FastAPI(
            title="clean-arch-template", version="0.1.0", lifespan=partial(self._lifespan, container)
        )
        for handler in container.handlers:
            app.include_router(handler.router())
        return app

    @asynccontextmanager
    async def _lifespan(self, container: Container, app: FastAPI) -> AsyncIterator[None]:
        """
        Example:
            >>> server._lifespan(container, app)  # doctest: +SKIP
            <contextlib._AsyncGeneratorContextManager object at 0x...>
        """
        try:
            yield
        finally:
            # uvicorn awaits lifespan shutdown inside its own serve(), so this reliably
            # completes; serve()'s own finally stays as the net for a boot that never starts.
            await container.aclose()

    def _configure_logging(self) -> None:
        """
        Example:
            >>> server._configure_logging()  # doctest: +SKIP
        """
        logging.basicConfig(
            level=getattr(logging, self._settings.log_level.upper(), logging.INFO),
            format="%(asctime)s %(levelname)s %(name)s %(message)s",
        )

    async def serve(self) -> None:
        """
        Example:
            >>> await server.serve()  # doctest: +SKIP
        """
        self._configure_logging()
        container = self._builder.wire()
        try:
            await container.start()
            config = uvicorn.Config(
                self.build_app(container), host=self.HOST, port=self._settings.port, log_config=None
            )
            await self._uvicorn_server_factory(config).serve()
        finally:
            await container.aclose()

    def run(self) -> None:
        """
        Example:
            >>> server.run()  # doctest: +SKIP
        """
        asyncio.run(self.serve())
