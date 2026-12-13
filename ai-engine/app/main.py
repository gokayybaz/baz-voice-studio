"""FastAPI application factory and entry point (`uv run baz-engine`)."""

from __future__ import annotations

import asyncio
import re
import secrets
import time
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import asynccontextmanager

import structlog
import uvicorn
from fastapi import Depends, FastAPI, Request, Response
from fastapi.exceptions import RequestValidationError
from fastapi.responses import JSONResponse
from pydantic import ValidationError
from starlette.exceptions import HTTPException as StarletteHTTPException

from app import __version__
from app.api import health
from app.api.responses import error_response
from app.api.security import UnauthorizedError, require_token
from app.config import Settings
from app.engine.device_manager import DeviceManager
from app.logging import configure_logging, get_logger

log = get_logger(__name__)

REQUEST_ID_HEADER = "X-Request-ID"
_VALID_REQUEST_ID = re.compile(r"^[A-Za-z0-9._-]{1,64}$")

_HTTP_CODES = {
    404: ("NOT_FOUND", "İstenen kaynak bulunamadı."),
    405: ("METHOD_NOT_ALLOWED", "Bu kaynak için HTTP metodu desteklenmiyor."),
}


def create_app(settings: Settings, device_manager: DeviceManager | None = None) -> FastAPI:
    devices = device_manager or DeviceManager()

    @asynccontextmanager
    async def lifespan(app: FastAPI) -> AsyncIterator[None]:
        # Hardware probing runs subprocesses; keep it off the event loop.
        await asyncio.to_thread(lambda: devices.report)
        log.info("AI engine hazır", version=__version__)
        yield
        log.info("AI engine kapatılıyor")

    app = FastAPI(
        title="BAZ Voice Studio AI Engine",
        version=__version__,
        lifespan=lifespan,
        # Internal API: interactive docs are served only outside production.
        docs_url="/docs" if settings.env != "production" else None,
        redoc_url=None,
        openapi_url="/openapi.json" if settings.env != "production" else None,
    )
    app.state.settings = settings
    app.state.device_manager = devices
    app.state.started_at = health.utc_now()
    app.state.started_monotonic = time.monotonic()

    app.include_router(health.router, prefix="/v1", dependencies=[Depends(require_token)])

    _register_middleware(app)
    _register_error_handlers(app)
    return app


def _register_middleware(app: FastAPI) -> None:
    @app.middleware("http")
    async def request_context(
        request: Request, call_next: Callable[[Request], Awaitable[Response]]
    ) -> Response:
        incoming = request.headers.get(REQUEST_ID_HEADER, "")
        req_id = incoming if _VALID_REQUEST_ID.match(incoming) else secrets.token_hex(16)
        request.state.request_id = req_id
        structlog.contextvars.bind_contextvars(request_id=req_id)
        start = time.perf_counter()
        try:
            response = await call_next(request)
        finally:
            structlog.contextvars.unbind_contextvars("request_id")
        response.headers[REQUEST_ID_HEADER] = req_id
        response.headers["X-Content-Type-Options"] = "nosniff"
        log.info(
            "http isteği",
            request_id=req_id,
            method=request.method,
            path=request.url.path,
            status=response.status_code,
            duration_ms=round((time.perf_counter() - start) * 1000, 3),
        )
        return response


def _register_error_handlers(app: FastAPI) -> None:
    @app.exception_handler(UnauthorizedError)
    async def unauthorized(request: Request, _exc: UnauthorizedError) -> JSONResponse:
        return error_response(
            request,
            401,
            code="UNAUTHORIZED",
            message="Geçerli bir engine token'ı gerekli.",
            headers={"WWW-Authenticate": "Bearer"},
        )

    @app.exception_handler(StarletteHTTPException)
    async def http_error(request: Request, exc: StarletteHTTPException) -> JSONResponse:
        code, message = _HTTP_CODES.get(exc.status_code, ("HTTP_ERROR", "İstek işlenemedi."))
        return error_response(request, exc.status_code, code=code, message=message)

    @app.exception_handler(RequestValidationError)
    async def validation_error(request: Request, exc: RequestValidationError) -> JSONResponse:
        fields = {".".join(str(p) for p in err["loc"]): err["msg"] for err in exc.errors()}
        return error_response(
            request,
            422,
            code="VALIDATION_FAILED",
            message="Gönderilen veriler geçersiz.",
            details={"fields": fields},
        )

    @app.exception_handler(Exception)
    async def unexpected_error(request: Request, exc: Exception) -> JSONResponse:
        log.error("beklenmeyen hata", exc_info=exc)
        return error_response(
            request,
            500,
            code="INTERNAL",
            message="Beklenmeyen bir hata oluştu. Ayrıntılar engine loglarına kaydedildi.",
        )


def format_settings_error(exc: ValidationError) -> str:
    """Human-readable config errors that never echo input values (they may be secrets)."""
    lines = ["hata: yapılandırma geçersiz:"]
    for err in exc.errors(include_input=False, include_url=False, include_context=False):
        field = ".".join(str(p) for p in err["loc"])
        message = err["msg"].removeprefix("Value error, ")
        lines.append(f"  - {field}: {message}" if field else f"  - {message}")
    return "\n".join(lines)


def run() -> None:
    """Console entry point: validate config, configure logging, serve."""
    try:
        settings = Settings()
    except ValidationError as exc:
        raise SystemExit(format_settings_error(exc)) from None
    configure_logging(settings)
    log.info(
        "BAZ Voice Studio AI engine başlatılıyor",
        addr=f"http://{settings.engine_host}:{settings.engine_port}",
        env=settings.env.value,
    )
    uvicorn.run(
        create_app(settings),
        host=settings.engine_host,
        port=settings.engine_port,
        log_config=None,
        access_log=False,
        server_header=False,
        timeout_graceful_shutdown=10,
    )


if __name__ == "__main__":
    run()
