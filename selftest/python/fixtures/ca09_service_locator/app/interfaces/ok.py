from typing import Protocol


class OkHandler(Protocol):
    def ping(self) -> None: ...


class BadLocatorUser:
    def __init__(self) -> None:
        self._app = None

    def read(self):
        return self._app.state.container  # CA-09 violation: service-locator shape
