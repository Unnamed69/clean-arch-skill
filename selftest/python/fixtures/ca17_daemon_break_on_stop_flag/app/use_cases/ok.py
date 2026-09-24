import asyncio
from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OkDto:
    value: int


class StopFlagDaemon:
    """CA-17 D-shape: the old check exempted any `while True` with its own `break`. This loop
    breaks on a stop flag AND waits on the clock every iteration — still a daemon, and the
    `break` must not exempt it (rules.md CA-17 Tripwire)."""

    def __init__(self) -> None:
        self._stop = False

    async def run(self) -> None:
        while True:  # CA-17 violation: breaks on a stop flag but still waits — still a daemon
            if self._stop:
                break
            await asyncio.sleep(1)
