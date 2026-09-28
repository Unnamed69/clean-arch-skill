"""Declarative classes need no constructor (CA-05): each base here once tripped a false positive."""

from enum import Enum, IntEnum, StrEnum
from typing import NamedTuple, TypedDict


class RatioFormula(TypedDict):
    numerator: str


class Point(NamedTuple):
    x: int


class Colour(Enum):
    RED = 1


class Level(IntEnum):
    LOW = 1


class Mode(StrEnum):
    ON = "on"
