import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { TooltipProvider } from "@/components/ui/tooltip";
import type * as ApiClientModule from "@/lib/api/client";
import type { EngineStatus, Health, Resources } from "@/lib/api/client";
import { renderWithIntl } from "@/test/intl";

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

/** Test için yönlendirilebilir EventSource. */
class FakeEventSource {
  static last: FakeEventSource | undefined;
  static readonly CLOSED = 2;
  readyState = 0;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  listeners = new Map<string, (e: MessageEvent<string>) => void>();
  constructor(readonly url: string) {
    FakeEventSource.last = this;
  }
  addEventListener(type: string, fn: (e: MessageEvent<string>) => void) {
    this.listeners.set(type, fn);
  }
  close() {
    this.readyState = 2;
  }
  emit(type: string, data: unknown) {
    this.listeners.get(type)?.({ data: JSON.stringify(data) } as MessageEvent<string>);
  }
}

const { ApiError } = await import("@/lib/api/client");
const { EventStreamProvider } = await import("./event-stream");
const { HardwareMonitor } = await import("./hardware-monitor");
const { SidebarStatus } = await import("./sidebar-status");

const health: Health = {
  status: "degraded",
  service: "baz-api",
  version: "0.1.0",
  commit: "abc",
  started_at: "2026-12-13T10:00:00Z",
  uptime_seconds: 7500,
  checks: [
    { name: "postgres", status: "ok", critical: true, latency_ms: 1.2 },
    { name: "engine", status: "fail", critical: false, latency_ms: 2000, error: "zaman aşımı" },
  ],
};

function resources(overrides: Partial<Resources> = {}): Resources {
  return {
    measured_at: "2026-12-13T12:00:00Z",
    sample_interval_ms: 2000,
    cpu: {
      usage_percent: 12.5,
      logical_cores: 14,
      physical_cores: 14,
      model: "Apple M4 Pro",
      load_average: { one: 2.5, five: 2, fifteen: 1.5 },
    },
    memory: {
      total_bytes: 25769803776,
      used_bytes: 15461882265,
      available_bytes: 10307921511,
      used_percent: 60,
      swap_total_bytes: 3221225472,
      swap_used_bytes: 1073741824,
      pressure: "warning",
    },
    disk: {
      path: "/veri",
      total_bytes: 494_384_795_648,
      free_bytes: 109_000_000_000,
      used_percent: 77.9,
    },
    gpu: { usage_percent: null },
    unavailable: [
      {
        metric: "gpu.usage_percent",
        reason: "macOS'ta GPU kullanımı yalnızca yönetici yetkisiyle okunabilir.",
      },
    ],
    ...overrides,
  };
}

const engineOk: EngineStatus = {
  status: "ok",
  version: "0.1.0",
  preferred_device: "mps",
  backends: [
    { name: "mps", available: true, reason: null },
    { name: "cuda", available: false, reason: "Bu makinede NVIDIA GPU yok." },
  ],
  hardware: {
    os: "Darwin",
    os_version: "27.2",
    machine: "arm64",
    cpu_model: "Apple M4 Pro",
    total_memory_bytes: 25769803776,
    unified_memory: true,
    gpu_names: ["Apple M4 Pro"],
  },
};

function renderWithQuery(ui: ReactNode) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return renderWithIntl(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <EventStreamProvider>{ui}</EventStreamProvider>
      </TooltipProvider>
    </QueryClientProvider>,
  );
}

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
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    renderWithIntl(
      <QueryClientProvider client={client}>
        <TooltipProvider>
          <EventStreamProvider>
            <SidebarStatus />
          </EventStreamProvider>
        </TooltipProvider>
      </QueryClientProvider>,
    );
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
