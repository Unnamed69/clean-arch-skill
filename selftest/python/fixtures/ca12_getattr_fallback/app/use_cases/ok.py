from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OkDto:
    value: int


class BadReader:
    def __init__(self, obj) -> None:
        self._obj = obj

    def read(self) -> str:
        return getattr(self._obj, "model_name", "unknown")  # CA-12 violation
