"""GET /v1/health — engine status and hardware/backend detection."""

from __future__ import annotations

import platform
import time
from dataclasses import asdict
from datetime import UTC, datetime

from fastapi import APIRouter, Request
from fastapi.responses import JSONResponse

from app import __version__
from app.api.responses import data_response
from app.engine.device_manager import DeviceManager

router = APIRouter()


@router.get("/health")
def health(request: Request) -> JSONResponse:
    devices: DeviceManager = request.app.state.device_manager
    started_at: datetime = request.app.state.started_at
    report = devices.report
    return data_response(
        request,
        {
            "status": "ok",
            "service": "baz-ai-engine",
            "version": __version__,
            "python": platform.python_version(),
            "started_at": started_at.isoformat().replace("+00:00", "Z"),
            "uptime_seconds": int(time.monotonic() - request.app.state.started_monotonic),
            "devices": {
                "preferred": report.preferred.value,
                "backends": [asdict(b) for b in report.backends],
            },
            "hardware": asdict(report.hardware),
            "runtimes": [],
        },
    )


def utc_now() -> datetime:
    return datetime.now(UTC)
