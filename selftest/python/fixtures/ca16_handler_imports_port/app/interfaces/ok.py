from app.use_cases.ports.bad_port import BadPort  # CA-16 violation: interfaces imports a port directly


class OkHandler:
    def __init__(self, port: BadPort) -> None:
        self._port = port
