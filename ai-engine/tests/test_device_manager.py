from __future__ import annotations

import platform

import pytest

from app.engine.device_manager import DeviceBackend, DeviceManager, RealSystemProbe
from tests.conftest import FakeProbe


def available(dm: DeviceManager) -> set[DeviceBackend]:
    return {b.backend for b in dm.report.backends if b.available}


def reason(dm: DeviceManager, backend: DeviceBackend) -> str | None:
    return next(b.reason for b in dm.report.backends if b.backend is backend)


def test_apple_silicon_supports_mps_mlx_cpu_but_never_cuda() -> None:
    dm = DeviceManager(FakeProbe(binaries={"nvidia-smi"}))  # nvidia-smi present must not matter

    assert available(dm) == {DeviceBackend.MPS, DeviceBackend.MLX, DeviceBackend.CPU}
    assert dm.report.preferred is DeviceBackend.MPS
    assert reason(dm, DeviceBackend.CUDA) == "macOS'ta CUDA desteklenmez"
    assert all(b.verified_by == "platform" for b in dm.report.backends)


def test_apple_silicon_hardware_details() -> None:
    hw = DeviceManager(FakeProbe()).report.hardware

    assert hw.cpu_model == "Apple M4 Pro"
    assert (hw.performance_cores, hw.efficiency_cores) == (8, 4)
    assert hw.unified_memory is True
    assert hw.total_memory_bytes == 24 * 1024**3
    assert len(hw.gpus) == 1
    gpu = hw.gpus[0]
    assert (gpu.name, gpu.vendor, gpu.cores, gpu.metal_family) == (
        "Apple M4 Pro",
        "Apple",
        16,
        "metal4",
    )


def test_rosetta_python_cannot_use_mps_or_mlx() -> None:
    dm = DeviceManager(FakeProbe(arch="x86_64"))

    assert available(dm) == {DeviceBackend.CPU}
    assert "Rosetta" in (reason(dm, DeviceBackend.MPS) or "")
    assert dm.report.preferred is DeviceBackend.CPU


def test_old_macos_versions() -> None:
    dm = DeviceManager(FakeProbe(macos="12.2.1"))
    assert DeviceBackend.MPS not in available(dm)
    assert DeviceBackend.MLX not in available(dm)

    dm = DeviceManager(FakeProbe(macos="13.0"))
    assert DeviceBackend.MPS in available(dm)
    assert DeviceBackend.MLX not in available(dm)


def test_missing_metal_gpu_disables_mps() -> None:
    dm = DeviceManager(FakeProbe(commands={"/usr/sbin/system_profiler": None}))

    assert DeviceBackend.MPS not in available(dm)
    assert reason(dm, DeviceBackend.MPS) == "Metal destekli GPU bulunamadı"


def test_malformed_system_profiler_output_is_tolerated() -> None:
    dm = DeviceManager(FakeProbe(commands={"/usr/sbin/system_profiler": "{not json"}))

    assert dm.report.hardware.gpus == ()
    assert DeviceBackend.CPU in available(dm)


def test_linux_with_nvidia_gpu() -> None:
    probe = FakeProbe(
        os_name="Linux",
        arch="x86_64",
        sysctls={},
        binaries={"nvidia-smi"},
        commands={"nvidia-smi": "NVIDIA GeForce RTX 4090, 24564"},
    )
    dm = DeviceManager(probe)

    assert available(dm) == {DeviceBackend.CUDA, DeviceBackend.CPU}
    assert dm.report.preferred is DeviceBackend.CUDA
    gpu = dm.report.hardware.gpus[0]
    assert gpu.name == "NVIDIA GeForce RTX 4090"
    assert gpu.memory_bytes == 24564 * 1024 * 1024
    assert dm.report.hardware.unified_memory is False


def test_linux_without_gpu_falls_back_to_cpu() -> None:
    dm = DeviceManager(FakeProbe(os_name="Linux", arch="x86_64", sysctls={}))

    assert available(dm) == {DeviceBackend.CPU}
    assert "nvidia-smi" in (reason(dm, DeviceBackend.CUDA) or "")


def test_select_respects_model_support_and_availability() -> None:
    dm = DeviceManager(FakeProbe())

    all_backends = [DeviceBackend.CUDA, DeviceBackend.MPS, DeviceBackend.CPU]
    assert dm.select(all_backends) is DeviceBackend.MPS
    assert dm.select([DeviceBackend.MLX, DeviceBackend.CPU]) is DeviceBackend.MLX
    assert dm.select([DeviceBackend.CPU]) is DeviceBackend.CPU
    assert dm.select([DeviceBackend.CUDA]) is None


def test_detection_runs_once() -> None:
    probe = FakeProbe()
    dm = DeviceManager(probe)
    _ = dm.report
    _ = dm.report

    assert len(probe.calls) == 1


@pytest.mark.skipif(
    platform.system() != "Darwin" or platform.machine() != "arm64",
    reason="Gerçek donanım testi yalnızca Apple Silicon'da çalışır",
)
def test_real_apple_silicon_detection() -> None:
    """Acceptance: on Apple Silicon the real probe reports mps=true, cuda=false."""
    report = DeviceManager(RealSystemProbe()).report

    assert report.is_available(DeviceBackend.MPS)
    assert not report.is_available(DeviceBackend.CUDA)
    assert report.hardware.unified_memory
    assert report.hardware.gpus, "system_profiler en az bir GPU döndürmeli"
