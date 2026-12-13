from __future__ import annotations

import json
from collections.abc import Iterator
from dataclasses import dataclass, field

import pytest
from fastapi.testclient import TestClient

from app.config import Settings
from app.engine.device_manager import DeviceManager
from app.main import create_app

TOKEN = "t" * 64

M4_PRO_GPU_JSON = json.dumps(
    {
        "SPDisplaysDataType": [
            {
                "_name": "Apple M4 Pro",
                "spdisplays_mtlgpufamilysupport": "spdisplays_metal4",
                "spdisplays_vendor": "sppci_vendor_Apple",
                "sppci_cores": "16",
                "sppci_model": "Apple M4 Pro",
            }
        ]
    }
)


@dataclass
class FakeProbe:
    """Configurable stand-in for RealSystemProbe."""

    os_name: str = "Darwin"
    arch: str = "arm64"
    macos: str = "15.2"
    sysctls: dict[str, str] = field(
        default_factory=lambda: {
            "hw.optional.arm64": "1",
            "machdep.cpu.brand_string": "Apple M4 Pro",
            "hw.perflevel0.physicalcpu": "8",
            "hw.perflevel1.physicalcpu": "4",
        }
    )
    commands: dict[str, str | None] = field(
        default_factory=lambda: {"/usr/sbin/system_profiler": M4_PRO_GPU_JSON}
    )
    binaries: set[str] = field(default_factory=set)
    memory: int = 24 * 1024**3
    calls: list[list[str]] = field(default_factory=list)

    def system(self) -> str:
        return self.os_name

    def machine(self) -> str:
        return self.arch

    def mac_version(self) -> str:
        return self.macos

    def sysctl(self, name: str) -> str | None:
        return self.sysctls.get(name)

    def run(self, args: list[str]) -> str | None:
        self.calls.append(args)
        return self.commands.get(args[0])

    def which(self, name: str) -> str | None:
        return f"/usr/bin/{name}" if name in self.binaries else None

    def total_memory(self) -> int:
        return self.memory

    def cpu_count(self, *, logical: bool) -> int | None:
        return 12


@pytest.fixture
def settings() -> Settings:
    return Settings(_env_file=None, env="test", engine_token=TOKEN)


@pytest.fixture
def client(settings: Settings) -> Iterator[TestClient]:
    app = create_app(settings, DeviceManager(FakeProbe()))
    with TestClient(app, raise_server_exceptions=False) as c:
        yield c


@pytest.fixture
def auth() -> dict[str, str]:
    return {"Authorization": f"Bearer {TOKEN}"}
