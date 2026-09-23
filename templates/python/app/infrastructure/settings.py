"""Settings: loaded once by `app/main.py`, read only here (this module), by providers, and by the
composition root (CA-08). No other ring imports this module — the layers contract enforces it.
"""

from __future__ import annotations

from pydantic_settings import BaseSettings, SettingsConfigDict


class Settings(BaseSettings):
    model_config = SettingsConfigDict(env_prefix="APP_")

    port: int = 8000
    log_level: str = "info"

    store_capacity: int = 1000
    greeting_max_name_length: int = 80

    notifications_enabled: bool = False
    notifier_url: str = "http://localhost:9999"
