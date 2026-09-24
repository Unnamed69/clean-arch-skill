import asyncio
from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OkDto:
    value: int


class BadLoop:
    def __init__(self) -> None:
        pass

    async def run(self) -> None:
        while True:  # CA-17 violation: waits on the clock, belongs in infrastructure/
            await asyncio.sleep(1)
