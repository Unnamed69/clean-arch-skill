from typing import Protocol


class OkHandler(Protocol):
    def ping(self) -> None:
        """
        Example:
            >>> ok_handler.ping()  # doctest: +SKIP
        """
        ...
