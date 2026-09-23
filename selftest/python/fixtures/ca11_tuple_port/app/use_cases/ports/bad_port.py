from typing import Protocol


class BadPort(Protocol):
    def load(self) -> tuple[str, int]: ...  # CA-11 violation: bare tuple crosses a port
