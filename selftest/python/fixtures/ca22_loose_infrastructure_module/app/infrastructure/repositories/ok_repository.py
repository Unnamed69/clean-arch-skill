"""CA-21 positive control: a repository importing from `use_cases.ports` only — the allowed
contract module — stays clean."""

from app.use_cases.ports.ok_port import OkPort


class OkRepository:
    def __init__(self, port: OkPort) -> None:
        self._port = port
