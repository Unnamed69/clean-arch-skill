"""The common shape every route-owning class exposes. A `Protocol` needs no `__init__` of its
own — declarative under CA-05."""

from __future__ import annotations

from typing import Protocol

from fastapi import APIRouter


class Handler(Protocol):
    def router(self) -> APIRouter:
        """
        Example:
            >>> handler.router()  # doctest: +SKIP
            <fastapi.routing.APIRouter object at 0x...>
        """
        ...
