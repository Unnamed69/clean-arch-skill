"""Proves CA-15's two behaviour claims: `wire()` builds the whole graph with no live dependency,
and a failed `start()` closes every provider it already opened.
"""

from __future__ import annotations

import pytest

from app.bootstrap.container_builder import ContainerBuilder
from app.infrastructure.settings import Settings


class _RecordingProvider:
    """A `Lifecycle` double that records open/close order and can be told to fail on open()."""

    def __init__(self, name: str, log: list[str], *, fail_open: bool = False) -> None:
        self._name = name
        self._log = log
        self._fail_open = fail_open

    async def open(self) -> None:
        if self._fail_open:
            raise RuntimeError(f"{self._name} failed to open")
        self._log.append(f"open:{self._name}")

    async def aclose(self) -> None:
        self._log.append(f"close:{self._name}")


def test_wire_builds_the_graph_with_no_live_dependency() -> None:
    settings = Settings(_env_file=None, notifications_enabled=False)

    container = ContainerBuilder(settings).wire()

    assert container.create_greeting is not None
    assert len(container.handlers) == 1
    assert len(container.providers) == 1  # store provider only; notifier off => no provider


async def test_a_failed_start_closes_every_provider_it_opened() -> None:
    log: list[str] = []
    settings = Settings(_env_file=None, notifications_enabled=True)
    builder = ContainerBuilder(
        settings,
        store_factory=lambda s: _RecordingProvider("store", log),
        notifier_factory=lambda s: _RecordingProvider("notifier", log, fail_open=True),
    )
    container = builder.wire()

    with pytest.raises(RuntimeError, match="notifier failed to open"):
        await container.start()
    await container.aclose()

    # `providers` already held BOTH providers before start() ran (wire() appends each the
    # instant it is constructed) — so aclose() walks both in reverse, even though the notifier's
    # own open() never completed. That is what makes every provider's aclose() need to be safe
    # to call whether or not open() ran; the store's close proves the pool that WAS opened is not
    # leaked, exactly like chat-v2's test_a_failed_start_closes_every_provider_it_opened.
    assert log == ["open:store", "close:notifier", "close:store"]
