from typing import Protocol


class OkHandler(Protocol):
    def ping(self) -> None: ...
