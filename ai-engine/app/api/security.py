"""Shared-token authentication between the Go backend and the engine."""

from __future__ import annotations

import secrets

from fastapi import Request

from app.config import Settings


class UnauthorizedError(Exception):
    """Raised when the bearer token is missing or wrong."""


def require_token(request: Request) -> None:
    settings: Settings = request.app.state.settings
    expected = settings.engine_token.get_secret_value()
    header = request.headers.get("Authorization", "")
    scheme, _, token = header.partition(" ")
    if scheme.lower() != "bearer" or not secrets.compare_digest(token.strip(), expected):
        raise UnauthorizedError
