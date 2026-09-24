"""A tiny vibe-coded module: no ring directories at all, several smells at once."""

import os
import time


class Database:
    pass


class Thing:
    def __init__(self):
        self.db = Database()  # constructor instantiates its own collaborator (CA-05 shape)

    def run(self):
        while True:  # unbounded scheduling loop outside any driver (CA-17 shape)
            time.sleep(1)

    def status(self):
        return getattr(self, "mode", "unknown")  # literal-name reflective read (CA-12 shape)


def fetch_config():  # module-level function reading env directly (CA-06 + CA-08 shape)
    return os.environ.get("SERVICE_URL")


try:
    import optional_speedup  # staged-delivery import guard (CA-10 shape)
except ImportError:
    optional_speedup = None
