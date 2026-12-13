from __future__ import annotations

import re

from fastapi import APIRouter
from fastapi.testclient import TestClient

from app.config import Settings
from app.engine.device_manager import DeviceManager
from app.main import create_app
from tests.conftest import TOKEN, FakeProbe


def test_health_returns_device_report(client: TestClient, auth: dict[str, str]) -> None:
    resp = client.get("/v1/health", headers=auth)

    assert resp.status_code == 200
    assert resp.headers["cache-control"] == "no-store"
    body = resp.json()
    data = body["data"]
    assert data["status"] == "ok"
    assert data["service"] == "baz-ai-engine"
    assert data["devices"]["preferred"] == "mps"
    backends = {b["backend"]: b["available"] for b in data["devices"]["backends"]}
    assert backends == {"mps": True, "mlx": True, "cuda": False, "cpu": True}
    assert data["hardware"]["cpu_model"] == "Apple M4 Pro"
    assert data["runtimes"] == []
    assert data["started_at"].endswith("Z")
    assert body["meta"]["request_id"] == resp.headers["x-request-id"]


def test_missing_or_wrong_token_is_rejected(client: TestClient) -> None:
    for headers in ({}, {"Authorization": "Bearer yanlis"}, {"Authorization": TOKEN}):
        resp = client.get("/v1/health", headers=headers)
        assert resp.status_code == 401
        assert resp.headers["www-authenticate"] == "Bearer"
        error = resp.json()["error"]
        assert error["code"] == "UNAUTHORIZED"
        assert error["message"]
        assert error["request_id"]


def test_unknown_route_and_method_use_standard_errors(client: TestClient) -> None:
    resp = client.get("/v1/yok")
    assert resp.status_code == 404
    assert resp.json()["error"]["code"] == "NOT_FOUND"

    resp = client.post("/v1/health", headers={"Authorization": f"Bearer {TOKEN}"})
    assert resp.status_code == 405
    assert resp.json()["error"]["code"] == "METHOD_NOT_ALLOWED"


def test_request_id_reused_when_valid_and_replaced_when_not(
    client: TestClient, auth: dict[str, str]
) -> None:
    resp = client.get("/v1/health", headers={**auth, "X-Request-ID": "go-backend.42"})
    assert resp.headers["x-request-id"] == "go-backend.42"

    resp = client.get("/v1/health", headers={**auth, "X-Request-ID": "<bad id>"})
    assert re.fullmatch(r"[0-9a-f]{32}", resp.headers["x-request-id"])


def test_unexpected_error_hides_details(settings: Settings) -> None:
    app = create_app(settings, DeviceManager(FakeProbe()))
    router = APIRouter()

    @router.get("/v1/patlat")
    def boom() -> None:
        raise RuntimeError("gizli iç ayrıntı")

    app.include_router(router)
    with TestClient(app, raise_server_exceptions=False) as client:
        resp = client.get("/v1/patlat")

    assert resp.status_code == 500
    assert resp.json()["error"]["code"] == "INTERNAL"
    assert "gizli" not in resp.text


def test_docs_disabled_in_production() -> None:
    prod = Settings(_env_file=None, env="production", engine_token=TOKEN)
    with TestClient(create_app(prod, DeviceManager(FakeProbe()))) as client:
        assert client.get("/docs").status_code == 404
        assert client.get("/openapi.json").status_code == 404
