import { screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModule from "@/lib/api/client";
import {
  FakeEventSource,
  renderWithQuery,
  sampleActivity,
  sampleEngine,
  sampleHealth,
  sampleResources,
} from "@/test/system";

const api = vi.hoisted(() => ({
  health: vi.fn(),
  resources: vi.fn(),
  engine: vi.fn(),
  activity: vi.fn(),
}));

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof ApiClientModule>();
  return {
    ...actual,
    fetchSystemHealth: api.health,
    fetchSystemResources: api.resources,
    fetchEngineStatus: api.engine,
    fetchSystemActivity: api.activity,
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
const { OverviewDashboard } = await import("./dashboard");

const card = (name: string) =>
  screen.getByRole("heading", { name }).closest("[data-slot=card]") as HTMLElement;

beforeEach(() => {
  vi.stubGlobal("EventSource", FakeEventSource);
  api.health.mockResolvedValue(sampleHealth);
  api.resources.mockResolvedValue(sampleResources());
  api.engine.mockResolvedValue(sampleEngine);
  api.activity.mockResolvedValue(sampleActivity);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

describe("OverviewDashboard", () => {
  it("sistem durumunu, engine cihazını ve ölçülen kaynakları gösterir", async () => {
    renderWithQuery(<OverviewDashboard />);
    expect(screen.getByRole("heading", { level: 1, name: "BAZ Voice Studio" })).toBeInTheDocument();

    await screen.findByText("12,5");
    const status = card("Sistem");
    expect(within(status).getByText("Kısıtlı")).toBeInTheDocument();
    expect(within(status).getByText("mps")).toBeInTheDocument();
    const services = within(status).getByRole("list", { name: "Servisler" });
    expect(within(services).getByText("PostgreSQL")).toBeInTheDocument();
    expect(within(services).getAllByRole("listitem")).toHaveLength(2);

    const resources = card("Kaynaklar");
    expect(within(resources).getByText("60,0")).toBeInTheDocument();
    expect(within(resources).getByText("Ölçülemiyor")).toBeInTheDocument();
    expect(within(resources).getAllByRole("progressbar")).toHaveLength(3); // GPU için çubuk yok
  });

  it("son etkinliği koda göre çevirir, bilinmeyen kodda kayıttaki metni kullanır", async () => {
    renderWithQuery(<OverviewDashboard />);
    await screen.findByText("API başlatıldı");
    const activity = card("Son etkinlik");
    expect(within(activity).getByText("Kuyrukta bekleyen iş birikti.")).toBeInTheDocument();
    expect(within(activity).getByText("Uyarı")).toBeInTheDocument();
    expect(within(activity).getAllByRole("listitem")).toHaveLength(2);
  });

  it("katalog senkron olayını çevirir (registry.synced)", async () => {
    api.activity.mockResolvedValue([
      {
        id: "01a27121-0000-7000-8000-000000000003",
        level: "INFO",
        source: "api",
        code: "registry.synced",
        message: "Model kataloğu senkronlandı: 2 eklendi, 0 güncellendi, 0 kaldırıldı.",
        created_at: "2026-12-14T03:30:00Z",
      },
    ]);
    renderWithQuery(<OverviewDashboard />);
    expect(await screen.findByText("Model kataloğu güncellendi")).toBeInTheDocument();
  });

  it("kayıt boşsa bunu söyler", async () => {
    api.activity.mockResolvedValue([]);
    renderWithQuery(<OverviewDashboard />);
    expect(await screen.findByText("Henüz kayıtlı olay yok.")).toBeInTheDocument();
  });

  it("etkinlik okunamazsa hata ve tekrar dene gösterir", async () => {
    api.activity.mockRejectedValue(
      new ApiError(
        "Sistem olayları okunamadı: veritabanına ulaşılamıyor.",
        503,
        "SERVICE_UNAVAILABLE",
      ),
    );
    renderWithQuery(<OverviewDashboard />);
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Etkinlik kaydı okunamadı");
    expect(within(alert).getByRole("button", { name: "Tekrar dene" })).toBeInTheDocument();
  });

  it("kütüphane kartlarında sayı uydurmaz, hangi fazda geleceğini söyler", async () => {
    renderWithQuery(<OverviewDashboard />);
    const library = card("Kütüphane");
    expect(within(library).getByText("Ses profilleri")).toBeInTheDocument();
    expect(within(library).getByText("Phase 03 ile gelecek", { exact: false })).toBeInTheDocument();
    expect(within(library).getByText("Phase 02 ile gelecek")).toBeInTheDocument();
    expect(within(library).queryByText(/^\d+$/)).not.toBeInTheDocument();
  });

  it("hızlı işlemler yalnızca çalışan sayfalara gider", async () => {
    renderWithQuery(<OverviewDashboard />);
    const links = within(card("Hızlı işlemler")).getAllByRole("link");
    expect(links.map((l) => l.getAttribute("href"))).toEqual([
      "/models/explore",
      "/models/installed",
      "/system/hardware",
    ]);
  });

  it("API kapalıysa eski değer göstermez", async () => {
    const down = new ApiError("x", 0, "NETWORK_ERROR");
    api.health.mockRejectedValue(down);
    api.resources.mockRejectedValue(down);
    api.engine.mockRejectedValue(down);
    renderWithQuery(<OverviewDashboard />);
    expect(await within(card("Sistem")).findByText("API'ye ulaşılamıyor")).toBeInTheDocument();
    expect(within(card("Kaynaklar")).queryByRole("progressbar")).not.toBeInTheDocument();
    expect(within(card("Sistem")).queryByText("mps")).not.toBeInTheDocument();
  });
});
