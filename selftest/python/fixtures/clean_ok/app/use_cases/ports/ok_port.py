from typing import Protocol


class OkPort(Protocol):
    def ping(self) -> None:
        """
        Example:
            >>> ok_port.ping()  # doctest: +SKIP
        """
        ...
