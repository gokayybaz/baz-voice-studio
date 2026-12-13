"""Engine configuration, read from environment variables and optional .env files.

Real environment variables always take precedence over .env values.
"""

from __future__ import annotations

import ipaddress
from enum import StrEnum
from pathlib import Path
from typing import Literal

from pydantic import Field, SecretStr, field_validator, model_validator
from pydantic_settings import BaseSettings, SettingsConfigDict

# The engine runs from ai-engine/, while the shared .env lives at the repo root.
DEFAULT_ENV_FILES = (Path("../.env"), Path(".env"))

MIN_TOKEN_LENGTH = 32


class Environment(StrEnum):
    DEVELOPMENT = "development"
    PRODUCTION = "production"
    TEST = "test"


LogLevel = Literal["DEBUG", "INFO", "WARN", "ERROR"]


class Settings(BaseSettings):
    model_config = SettingsConfigDict(
        env_prefix="BAZ_",
        env_file=DEFAULT_ENV_FILES,
        env_file_encoding="utf-8",
        extra="ignore",
    )

    env: Environment = Environment.DEVELOPMENT
    log_level: LogLevel = "INFO"
    engine_host: str = "127.0.0.1"
    engine_port: int = Field(default=8420, ge=1, le=65535)
    engine_allow_remote: bool = False
    engine_token: SecretStr = SecretStr("")

    @field_validator("log_level", mode="before")
    @classmethod
    def _normalize_log_level(cls, value: object) -> object:
        return value.strip().upper() if isinstance(value, str) else value

    @model_validator(mode="after")
    def _validate(self) -> Settings:
        if not self.engine_allow_remote and not _is_loopback(self.engine_host):
            raise ValueError(
                f"BAZ_ENGINE_HOST {self.engine_host!r} bir loopback adresi değil; "
                "dış ağa açmak için BAZ_ENGINE_ALLOW_REMOTE=true gerekir"
            )
        token = self.engine_token.get_secret_value()
        if len(token) < MIN_TOKEN_LENGTH:
            raise ValueError(
                f"BAZ_ENGINE_TOKEN en az {MIN_TOKEN_LENGTH} karakter olmalı. "
                "Repo kökünde 'make setup' çalıştırarak üretebilirsiniz."
            )
        return self


def _is_loopback(host: str) -> bool:
    if host == "localhost":
        return True
    try:
        return ipaddress.ip_address(host).is_loopback
    except ValueError:
        return False
