"""Contract tests: real engine responses must match contracts/engine.openapi.yaml.

The contract is the single source of truth. A field added to a response without
updating the contract fails here (the schemas use additionalProperties: false).
"""

from __future__ import annotations

import json
from pathlib import Path

import pytest
from fastapi.testclient import TestClient
from httpx2 import Response
from openapi_core import OpenAPI
from openapi_core.testing import MockRequest, MockResponse
from openapi_core.validation.response.exceptions import InvalidData

from app.config import Settings
from app.engine.device_manager import DeviceManager, RealSystemProbe
from app.main import create_app

SPEC_PATH = Path(__file__).resolve().parents[2] / "contracts" / "engine.openapi.yaml"
HOST = "http://127.0.0.1:8420"


@pytest.fixture(scope="module")
def spec() -> OpenAPI:
    return OpenAPI.from_file_path(str(SPEC_PATH))


def validate(spec: OpenAPI, path: str, resp: Response, *, headers: dict[str, str]) -> None:
    request = MockRequest(HOST, "get", f"/v1{path}", headers=headers)
    response = MockResponse(
        resp.content,
        status_code=resp.status_code,
        headers=dict(resp.headers),
        content_type=resp.headers["content-type"].split(";")[0],
    )
    spec.validate_response(request, response)


def test_spec_is_valid_openapi(spec: OpenAPI) -> None:
    spec.check_spec()


def test_health_matches_contract(spec: OpenAPI, client: TestClient, auth: dict[str, str]) -> None:
    resp = client.get("/v1/health", headers=auth)
    assert resp.status_code == 200
    validate(spec, "/health", resp, headers=auth)


def test_health_on_real_hardware_matches_contract(
    spec: OpenAPI, settings: Settings, auth: dict[str, str]
) -> None:
    # Real probe: the values of this machine (e.g. null GPU memory on Apple Silicon)
    # must fit the contract too, not only the fake ones.
    with TestClient(create_app(settings, DeviceManager(RealSystemProbe()))) as real:
        resp = real.get("/v1/health", headers=auth)
    assert resp.status_code == 200
    validate(spec, "/health", resp, headers=auth)


def test_unauthorized_matches_contract(spec: OpenAPI, client: TestClient) -> None:
    resp = client.get("/v1/health")
    assert resp.status_code == 401
    validate(spec, "/health", resp, headers={})


def test_undocumented_field_breaks_contract(
    spec: OpenAPI, client: TestClient, auth: dict[str, str]
) -> None:
    resp = client.get("/v1/health", headers=auth)
    body = resp.json()
    body["data"]["undocumented"] = True
    tampered = Response(200, headers=resp.headers, content=json.dumps(body).encode())
    with pytest.raises(InvalidData) as excinfo:
        validate(spec, "/health", tampered, headers=auth)
    assert "undocumented" in str(excinfo.value.__cause__)
