from typing import Protocol


class OkPort(Protocol):
    def ping(self) -> None: ...
