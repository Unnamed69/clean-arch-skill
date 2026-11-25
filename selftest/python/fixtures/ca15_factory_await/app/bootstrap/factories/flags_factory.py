class FlagsFactory:
    def __init__(self, source) -> None:
        self._source = source

    async def current(self):  # CA-15 violation: a feature factory wires and never awaits
        return await self._source.read()
