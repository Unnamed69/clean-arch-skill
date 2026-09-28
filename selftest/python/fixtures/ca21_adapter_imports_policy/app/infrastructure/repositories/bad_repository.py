"""CA-21 violation: an adapter importing a use_cases POLICY module directly, not through
ports/dto/errors/config."""

from app.use_cases.policy import GreetingRenderer


class BadRepository:
    def __init__(self) -> None:
        self._policy = GreetingRenderer()
