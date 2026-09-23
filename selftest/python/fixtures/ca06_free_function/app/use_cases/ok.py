from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OkDto:
    value: int


def free_helper(x: int) -> int:  # CA-06 violation: module-level function outside utils/
    return x
