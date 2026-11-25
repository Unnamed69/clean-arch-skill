from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OkDto:
    value: int
