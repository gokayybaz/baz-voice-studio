"""Hardware and execution-backend detection.

The orchestrator deliberately does not import ML frameworks (ADR-004), so it
detects what the *platform* supports:

- ``mps``  — PyTorch Metal backend: native arm64 macOS >= 12.3 with a Metal GPU.
- ``mlx``  — Apple MLX: native arm64 macOS >= 13.5.
- ``cuda`` — NVIDIA GPU reported by ``nvidia-smi``. Never selected on macOS.
- ``cpu``  — always available.

Each backend reports ``verified_by``: ``"platform"`` means hardware/OS support
was confirmed by system probes; framework-level checks (e.g.
``torch.backends.mps.is_available()``) run inside the isolated model runtimes.
"""

from __future__ import annotations

import json
import platform
import shutil
import subprocess
from dataclasses import dataclass, field
from enum import StrEnum
from functools import cached_property
from typing import Literal, Protocol

import psutil

from app.logging import get_logger

log = get_logger(__name__)

MPS_MIN_MACOS = (12, 3)
MLX_MIN_MACOS = (13, 5)
PROBE_TIMEOUT_SECONDS = 5.0


class DeviceBackend(StrEnum):
    MPS = "mps"
    MLX = "mlx"
    CUDA = "cuda"
    CPU = "cpu"


# Preference when a model supports several backends.
PREFERENCE_ORDER: tuple[DeviceBackend, ...] = (
    DeviceBackend.CUDA,
    DeviceBackend.MPS,
    DeviceBackend.MLX,
    DeviceBackend.CPU,
)


@dataclass(frozen=True, slots=True)
class GpuInfo:
    name: str
    vendor: str
    cores: int | None = None
    memory_bytes: int | None = None
    metal_family: str | None = None


@dataclass(frozen=True, slots=True)
class HardwareInfo:
    os: str
    os_version: str
    machine: str
    native_arm64: bool
    cpu_model: str
    cpu_physical_cores: int | None
    cpu_logical_cores: int | None
    performance_cores: int | None
    efficiency_cores: int | None
    total_memory_bytes: int
    unified_memory: bool
    gpus: tuple[GpuInfo, ...]


@dataclass(frozen=True, slots=True)
class BackendStatus:
    backend: DeviceBackend
    available: bool
    verified_by: Literal["platform"] = "platform"
    reason: str | None = None


@dataclass(frozen=True, slots=True)
class DeviceReport:
    hardware: HardwareInfo
    backends: tuple[BackendStatus, ...]
    preferred: DeviceBackend = field(init=False)

    def __post_init__(self) -> None:
        available = {b.backend for b in self.backends if b.available}
        preferred = next(b for b in PREFERENCE_ORDER if b in available or b is DeviceBackend.CPU)
        object.__setattr__(self, "preferred", preferred)

    def is_available(self, backend: DeviceBackend) -> bool:
        return any(b.backend is backend and b.available for b in self.backends)


class SystemProbe(Protocol):
    """Source of raw system facts. Replaced by a fake in tests."""

    def system(self) -> str: ...
    def machine(self) -> str: ...
    def mac_version(self) -> str: ...
    def sysctl(self, name: str) -> str | None: ...
    def run(self, args: list[str]) -> str | None: ...
    def which(self, name: str) -> str | None: ...
    def total_memory(self) -> int: ...
    def cpu_count(self, *, logical: bool) -> int | None: ...


class RealSystemProbe:
    def system(self) -> str:
        return platform.system()

    def machine(self) -> str:
        return platform.machine()

    def mac_version(self) -> str:
        return platform.mac_ver()[0]

    def sysctl(self, name: str) -> str | None:
        return self.run(["/usr/sbin/sysctl", "-n", name])

    def run(self, args: list[str]) -> str | None:
        try:
            result = subprocess.run(  # noqa: S603 — trusted, fixed argv.
                args,
                capture_output=True,
                text=True,
                timeout=PROBE_TIMEOUT_SECONDS,
                check=False,
            )
        except (OSError, subprocess.SubprocessError) as exc:
            log.debug("sistem sorgusu başarısız", args=args, error=str(exc))
            return None
        if result.returncode != 0:
            return None
        return result.stdout.strip()

    def which(self, name: str) -> str | None:
        return shutil.which(name)

    def total_memory(self) -> int:
        return psutil.virtual_memory().total

    def cpu_count(self, *, logical: bool) -> int | None:
        return psutil.cpu_count(logical=logical)


def _parse_version(version: str) -> tuple[int, ...]:
    parts: list[int] = []
    for piece in version.split("."):
        if not piece.isdigit():
            break
        parts.append(int(piece))
    return tuple(parts)


def _to_int(value: str | None) -> int | None:
    if value is None:
        return None
    try:
        return int(value.strip())
    except ValueError:
        return None


class DeviceManager:
    """Detects hardware once and answers backend questions."""

    def __init__(self, probe: SystemProbe | None = None) -> None:
        self._probe: SystemProbe = probe or RealSystemProbe()

    @cached_property
    def report(self) -> DeviceReport:
        hardware = self._detect_hardware()
        backends = (
            self._detect_mps(hardware),
            self._detect_mlx(hardware),
            self._detect_cuda(hardware),
            BackendStatus(DeviceBackend.CPU, available=True),
        )
        report = DeviceReport(hardware=hardware, backends=backends)
        log.info(
            "donanım tespit edildi",
            cpu=hardware.cpu_model,
            memory_gb=round(hardware.total_memory_bytes / 1024**3, 1),
            available=[b.backend.value for b in backends if b.available],
            preferred=report.preferred.value,
        )
        return report

    def select(self, supported: list[DeviceBackend]) -> DeviceBackend | None:
        """Pick the best available backend among those a model supports."""
        for backend in PREFERENCE_ORDER:
            if backend in supported and self.report.is_available(backend):
                return backend
        return None

    # ── detection ────────────────────────────────────────────────

    def _detect_hardware(self) -> HardwareInfo:
        p = self._probe
        system = p.system()
        machine = p.machine()

        if system == "Darwin":
            os_version = p.mac_version()
            # A Rosetta (x86_64) Python reports machine()=x86_64 even on Apple
            # Silicon; MPS/MLX are not usable from such a process.
            native_arm64 = machine == "arm64"
            apple_silicon = p.sysctl("hw.optional.arm64") == "1"
            cpu_model = p.sysctl("machdep.cpu.brand_string") or "bilinmiyor"
            perf = _to_int(p.sysctl("hw.perflevel0.physicalcpu")) if apple_silicon else None
            eff = _to_int(p.sysctl("hw.perflevel1.physicalcpu")) if apple_silicon else None
            gpus = self._mac_gpus()
            unified = apple_silicon
        else:
            os_version = platform.release()
            native_arm64 = machine in {"arm64", "aarch64"}
            cpu_model = platform.processor() or machine
            perf = eff = None
            gpus = self._nvidia_gpus()
            unified = False

        return HardwareInfo(
            os=system,
            os_version=os_version,
            machine=machine,
            native_arm64=native_arm64,
            cpu_model=cpu_model,
            cpu_physical_cores=p.cpu_count(logical=False),
            cpu_logical_cores=p.cpu_count(logical=True),
            performance_cores=perf,
            efficiency_cores=eff,
            total_memory_bytes=p.total_memory(),
            unified_memory=unified,
            gpus=gpus,
        )

    def _mac_gpus(self) -> tuple[GpuInfo, ...]:
        raw = self._probe.run(["/usr/sbin/system_profiler", "SPDisplaysDataType", "-json"])
        if not raw:
            return ()
        try:
            entries = json.loads(raw).get("SPDisplaysDataType", [])
        except json.JSONDecodeError:
            return ()
        gpus: list[GpuInfo] = []
        for entry in entries:
            metal = entry.get("spdisplays_mtlgpufamilysupport")
            gpus.append(
                GpuInfo(
                    name=entry.get("sppci_model") or entry.get("_name", "bilinmiyor"),
                    vendor=str(entry.get("spdisplays_vendor", "")).removeprefix("sppci_vendor_"),
                    cores=_to_int(entry.get("sppci_cores")),
                    metal_family=metal.removeprefix("spdisplays_") if metal else None,
                )
            )
        return tuple(gpus)

    def _nvidia_gpus(self) -> tuple[GpuInfo, ...]:
        if not self._probe.which("nvidia-smi"):
            return ()
        raw = self._probe.run(
            ["nvidia-smi", "--query-gpu=name,memory.total", "--format=csv,noheader,nounits"]
        )
        if not raw:
            return ()
        gpus: list[GpuInfo] = []
        for line in raw.splitlines():
            name, _, mem_mib = line.partition(",")
            mib = _to_int(mem_mib)
            gpus.append(
                GpuInfo(
                    name=name.strip(),
                    vendor="NVIDIA",
                    memory_bytes=mib * 1024 * 1024 if mib is not None else None,
                )
            )
        return tuple(gpus)

    def _detect_mps(self, hw: HardwareInfo) -> BackendStatus:
        backend = DeviceBackend.MPS
        if hw.os != "Darwin":
            return BackendStatus(backend, False, reason="MPS yalnızca macOS'ta kullanılabilir")
        if not hw.native_arm64:
            return BackendStatus(
                backend, False, reason="Python yerel arm64 olarak çalışmıyor (Rosetta?)"
            )
        if _parse_version(hw.os_version) < MPS_MIN_MACOS:
            return BackendStatus(backend, False, reason="macOS 12.3 veya üstü gerekli")
        if not any(g.metal_family for g in hw.gpus):
            return BackendStatus(backend, False, reason="Metal destekli GPU bulunamadı")
        return BackendStatus(backend, True)

    def _detect_mlx(self, hw: HardwareInfo) -> BackendStatus:
        backend = DeviceBackend.MLX
        if hw.os != "Darwin" or not hw.native_arm64:
            return BackendStatus(backend, False, reason="MLX yalnızca Apple Silicon'da çalışır")
        if _parse_version(hw.os_version) < MLX_MIN_MACOS:
            return BackendStatus(backend, False, reason="macOS 13.5 veya üstü gerekli")
        return BackendStatus(backend, True)

    def _detect_cuda(self, hw: HardwareInfo) -> BackendStatus:
        backend = DeviceBackend.CUDA
        if hw.os == "Darwin":
            return BackendStatus(backend, False, reason="macOS'ta CUDA desteklenmez")
        if not any(g.vendor == "NVIDIA" for g in hw.gpus):
            return BackendStatus(backend, False, reason="NVIDIA GPU bulunamadı (nvidia-smi)")
        return BackendStatus(backend, True)
