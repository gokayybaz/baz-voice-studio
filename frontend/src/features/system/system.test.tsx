import { act, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModule from "@/lib/api/client";
import {
  FakeEventSource,
  renderWithQuery,
  sampleEngine,
  sampleHealth,
  sampleResources,
} from "@/test/system";

const api = vi.hoisted(() => ({
  health: vi.fn(),
  resources: vi.fn(),
  engine: vi.fn(),
}));

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof ApiClientModule>();
  return {
    ...actual,
    fetchSystemHealth: api.health,
    fetchSystemResources: api.resources,
    fetchEngineStatus: api.engine,
    eventsUrl: () => "http://api.test/events",
  };
});
vi.mock("@/i18n/navigation", () => ({
  Link: ({ href, children, ...rest }: { href: string; children: ReactNode }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

const { ApiError } = await import("@/lib/api/client");
const { HardwareMonitor } = await import("./hardware-monitor");
const { SidebarStatus } = await import("./sidebar-status");

const health = sampleHealth;
const resources = sampleResources;
const engineOk = sampleEngine;

beforeEach(() => {
  vi.stubGlobal("EventSource", FakeEventSource);
  api.health.mockResolvedValue(health);
  api.resources.mockResolvedValue(resources());
  api.engine.mockResolvedValue(engineOk);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

describe("HardwareMonitor", () => {
  it("ölçülen değerleri gösterir, ölçülemeyeni nedeniyle belirtir", async () => {
    renderWithQuery(<HardwareMonitor />);

    expect(await screen.findByRole("heading", { name: "İşlemci" })).toBeInTheDocument();
    expect(screen.getByText("12,5")).toBeInTheDocument();
    expect(screen.getByText("Bellek baskısı: Uyarı")).toBeInTheDocument();
    expect(screen.getByText("14,4 GB / 24,0 GB")).toBeInTheDocument();
    expect(screen.getByText("Boş: 109 GB / 494 GB")).toBeInTheDocument();

    const gpu = screen
      .getByRole("heading", { name: "GPU" })
      .closest("[data-slot=card]") as HTMLElement;
    expect(within(gpu).getByText("Ölçülemiyor")).toBeInTheDocument();
    expect(within(gpu).getByText(/yönetici yetkisiyle/)).toBeInTheDocument();
    expect(within(gpu).queryByRole("progressbar")).not.toBeInTheDocument();
  });

  it("servis kontrollerini ve engine cihazlarını gösterir", async () => {
    renderWithQuery(<HardwareMonitor />);
    const services = (await screen.findByRole("heading", { name: "Servisler" })).closest(
      "[data-slot=card]",
    ) as HTMLElement;
    expect(within(services).getByText("Zaman aşımı")).toBeInTheDocument();
    expect(within(services).getByText(/Çalışma süresi: 2 sa\.? 5 dk/)).toBeInTheDocument();

    const engine = (await screen.findByRole("heading", { name: "AI Engine" })).closest(
      "[data-slot=card]",
    ) as HTMLElement;
    // Tercih edilen cihaz rozeti + cihaz listesi (MPS ve CUDA).
    expect(within(engine).getAllByText("mps")).toHaveLength(2);
    expect(within(engine).getByText("cuda")).toBeInTheDocument();
    expect(within(engine).getByText("Bu makinede NVIDIA GPU yok.")).toBeInTheDocument();
  });

  it("engine yapılandırılmamışsa ne yapılacağını söyler", async () => {
    api.engine.mockResolvedValue({
      status: "not_configured",
      version: null,
      preferred_device: null,
      backends: [],
      hardware: null,
    });
    renderWithQuery(<HardwareMonitor />);
    expect(await screen.findByText(/make setup/)).toBeInTheDocument();
  });

  it("API'ye ulaşılamazsa hata ve tekrar dene gösterir", async () => {
    api.health.mockRejectedValue(
      new ApiError("API'ye ulaşılamadı. Backend çalışıyor mu?", 0, "NETWORK_ERROR"),
    );
    renderWithQuery(<HardwareMonitor />);
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Sistem bilgisi alınamadı");
    expect(within(alert).getByRole("button", { name: "Tekrar dene" })).toBeInTheDocument();
  });

  it("SSE ile gelen ölçüm ekranı günceller", async () => {
    renderWithQuery(<HardwareMonitor />);
    expect(await screen.findByText("12,5")).toBeInTheDocument();

    act(() => {
      FakeEventSource.last?.onopen?.();
      FakeEventSource.last?.emit("system.resources", {
        id: "1",
        type: "system.resources",
        source: "api",
        time: "2026-12-13T12:00:02Z",
        data: resources({ cpu: { ...resources().cpu, usage_percent: 87.25 } }),
      });
    });
    expect(await screen.findByText("87,3")).toBeInTheDocument();
    expect(screen.getByText("Canlı")).toBeInTheDocument();
    expect(FakeEventSource.last?.url).toBe("http://api.test/events");
  });
});

describe("SidebarStatus", () => {
  it("API sonradan düşerse önbellekteki eski değerleri göstermez", async () => {
    const { client } = renderWithQuery(<SidebarStatus />);
    await screen.findByRole("link", { name: /RAM 60,0%/ });

    api.health.mockRejectedValue(new ApiError("x", 0, "NETWORK_ERROR"));
    await act(() => client.refetchQueries({ queryKey: ["system", "health"] }));
    expect(
      await screen.findByRole("link", { name: "Sistem durumu: API'ye ulaşılamıyor" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/MPS|RAM/)).not.toBeInTheDocument();
  });

  it("durumu, cihazı ve bellek kullanımını gösterir", async () => {
    renderWithQuery(<SidebarStatus />);
    const link = await screen.findByRole("link", {
      name: /Sistem durumu: Kısıtlı · MPS · RAM 60,0%/,
    });
    expect(link).toHaveAttribute("href", "/system/hardware");
  });

  it("API kapalıysa bunu söyler ve değer uydurmaz", async () => {
    api.health.mockRejectedValue(new ApiError("x", 0, "NETWORK_ERROR"));
    api.resources.mockRejectedValue(new ApiError("x", 0, "NETWORK_ERROR"));
    api.engine.mockRejectedValue(new ApiError("x", 0, "NETWORK_ERROR"));
    renderWithQuery(<SidebarStatus />);
    await waitFor(() =>
      expect(
        screen.getByRole("link", { name: "Sistem durumu: API'ye ulaşılamıyor" }),
      ).toBeInTheDocument(),
    );
    expect(screen.queryByText(/RAM/)).not.toBeInTheDocument();
  });
});
