class ContainerBuilder:
    def __init__(self) -> None:
        pass

    async def wire(self):  # CA-15 violation: the wiring module must never await
        return None
