"""Entry point: load settings once, hand them to `Server`, run.

`main` is the one free function CA-06 allow-lists outside `app/utils/` by name — the entry point
has no constructor to sit on.
"""

from __future__ import annotations

from app.bootstrap.container_builder import ContainerBuilder
from app.bootstrap.server import Server
from app.infrastructure.settings import Settings


def main() -> None:
    """
    Example:
        >>> main()  # doctest: +SKIP
    """
    settings = Settings()
    Server(settings, ContainerBuilder(settings)).run()


if __name__ == "__main__":
    main()
