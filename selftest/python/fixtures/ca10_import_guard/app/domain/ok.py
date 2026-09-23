from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OkEntity:
    value: int
