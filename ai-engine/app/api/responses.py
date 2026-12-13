"""Standard response envelopes, identical to the Go backend's format.

Success: {"data": ..., "meta": {"request_id": "..."}}
Error:   {"error": {"code": "...", "message": "...", "details": {...}, "request_id": "..."}}
"""

from __future__ import annotations

from typing import Any

from fastapi import Request
from fastapi.responses import JSONResponse

NO_STORE = {"Cache-Control": "no-store"}


def request_id(request: Request) -> str:
    value = getattr(request.state, "request_id", "")
    return value if isinstance(value, str) else ""


def data_response(request: Request, data: Any, status_code: int = 200) -> JSONResponse:  # noqa: ANN401
    return JSONResponse(
        {"data": data, "meta": {"request_id": request_id(request)}},
        status_code=status_code,
        headers=NO_STORE,
    )


def error_response(
    request: Request,
    status_code: int,
    *,
    code: str,
    message: str,
    details: dict[str, Any] | None = None,
    headers: dict[str, str] | None = None,
) -> JSONResponse:
    body: dict[str, Any] = {"code": code, "message": message, "request_id": request_id(request)}
    if details:
        body["details"] = details
    return JSONResponse(
        {"error": body}, status_code=status_code, headers={**NO_STORE, **(headers or {})}
    )
