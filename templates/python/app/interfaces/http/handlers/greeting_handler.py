"""POST /greetings — the one route this template ships.

CA-16: the constructor takes the INTERACTOR (`CreateGreeting`), never a port — the handler has no
type from `use_cases/ports` in its signature, only the transport-facing request model declared
right here (`BaseModel` is declarative, allow-listed by CA-05).
"""

from __future__ import annotations

from fastapi import APIRouter
from pydantic import BaseModel

from app.use_cases.dto.greeting_response import GreetingResponse
from app.use_cases.greetings.create_greeting import CreateGreeting


class CreateGreetingRequest(BaseModel):
    name: str


class GreetingHandler:
    def __init__(self, create_greeting: CreateGreeting) -> None:
        self._create_greeting = create_greeting

    def router(self) -> APIRouter:
        """
        Example:
            >>> greeting_handler.router()  # doctest: +SKIP
            <fastapi.routing.APIRouter object at 0x...>
        """
        router = APIRouter()
        router.add_api_route("/greetings", self.create, methods=["POST"], response_model=GreetingResponse)
        return router

    async def create(self, request: CreateGreetingRequest) -> GreetingResponse:
        """
        Example:
            >>> await greeting_handler.create(CreateGreetingRequest(name="Ada"))  # doctest: +SKIP
            GreetingResponse(id='0c7d2f4e9b1a4c3d8e6f5a2b1c0d9e8f', message='Hello, Ada!', notified=False)
        """
        return await self._create_greeting.execute(request.name)
