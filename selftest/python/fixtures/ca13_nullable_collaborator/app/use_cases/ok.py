from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OkDto:
    value: int


class Expander:
    def __init__(self) -> None:
        pass


class BadService:
    def __init__(self, expander: Expander | None = None) -> None:  # CA-13 violation
        self._expander = expander
