import { act, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { renderWithIntl } from "@/test/intl";
import { useUiStore } from "@/stores/ui";

const pathname = vi.hoisted(() => ({ value: "/" }));

// next-intl gezinme yardımcıları Next router'ına bağlı; testte basit karşılıklarıyla değiştirilir.
vi.mock("@/i18n/navigation", () => ({
  usePathname: () => pathname.value,
  useRouter: () => ({ replace: vi.fn(), push: vi.fn() }),
  Link: ({ href, children, ...rest }: { href: string; children: ReactNode }) => (
    <a href={href} {...rest}>
      {children}
    </a>
  ),
}));

vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: vi.fn(), push: vi.fn() }) }));

const { SidebarNav } = await import("./sidebar-nav");
const { PagePlaceholder } = await import("./page-placeholder");
const { pages } = await import("./nav");
const { Topbar } = await import("./topbar");
const { InspectorPanel, InspectorSlot } = await import("./inspector");
const { TooltipProvider } = await import("@/components/ui/tooltip");

beforeEach(() => {
  pathname.value = "/";
  useUiStore.setState({
    sidebarCollapsed: false,
    mobileNavOpen: false,
    inspectorOpen: false,
    inspectorMounted: 0,
  });
});

describe("SidebarNav", () => {
  it("grupları ve tüm sayfaları Türkçe listeler", () => {
    renderWithIntl(<SidebarNav />);
    const nav = screen.getByRole("navigation", { name: "Ana gezinme" });
    for (const group of [
      "Çalışma Alanı",
      "Ses Stüdyosu",
      "Ses Araçları",
      "AI Modelleri",
      "Sistem",
    ]) {
      expect(within(nav).getByRole("list", { name: group })).toBeInTheDocument();
    }
    expect(within(nav).getAllByRole("link")).toHaveLength(19);
  });

  it("geçerli sayfayı aria-current ile işaretler", () => {
    pathname.value = "/voices/new";
    renderWithIntl(<SidebarNav />);
    expect(screen.getByRole("link", { name: "Ses Klonlama" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByRole("link", { name: "Ses Kütüphanesi" })).not.toHaveAttribute(
      "aria-current",
    );
  });

  it("daraltılmışken adlar erişilebilir kalır", () => {
    renderWithIntl(
      <TooltipProvider>
        <SidebarNav collapsed />
      </TooltipProvider>,
    );
    expect(screen.getByRole("link", { name: "Metinden Sese" })).toBeInTheDocument();
    expect(screen.getByText("Metinden Sese")).toHaveClass("sr-only");
  });

  it("İngilizce çevirir", () => {
    renderWithIntl(<SidebarNav />, { locale: "en" });
    expect(screen.getByRole("navigation", { name: "Main navigation" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Voice Cloning" })).toBeInTheDocument();
  });
});

describe("PagePlaceholder", () => {
  it("fazı açıkça belirtir ve sahte içerik göstermez", () => {
    renderWithIntl(<PagePlaceholder page="voiceClone" />);
    expect(screen.getByRole("heading", { level: 1, name: "Ses Klonlama" })).toBeInTheDocument();
    expect(screen.getByText("Bu sayfa Phase 03 kapsamında geliştirilecek")).toBeInTheDocument();
    expect(screen.getByTestId("phase-badge")).toHaveTextContent("Geliştirme aşamasında · Phase 03");
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("spike'a bağlı sayfada spike numarasını gösterir", () => {
    // Şu an spike'a bağlı sayfa yok; kayıt geçici olarak değiştirilir.
    const original = pages.jobs;
    pages.jobs = { phase: 2, spike: "02.04" };
    try {
      renderWithIntl(<PagePlaceholder page="jobs" />);
      expect(
        screen.getByText("Bu sayfa Spike 02.04 kapsamında geliştirilecek"),
      ).toBeInTheDocument();
    } finally {
      pages.jobs = original;
    }
  });
});

describe("Topbar", () => {
  it("konumu (grup / sayfa) gösterir ve mobil menüyü açar", async () => {
    pathname.value = "/models/explore";
    renderWithIntl(<Topbar />);
    const crumb = screen.getByRole("navigation", { name: "Konum" });
    expect(within(crumb).getByText("AI Modelleri")).toBeInTheDocument();
    expect(within(crumb).getByText("Model Kaşifi")).toHaveAttribute("aria-current", "page");

    await userEvent.click(screen.getByRole("button", { name: "Menüyü aç" }));
    expect(useUiStore.getState().mobileNavOpen).toBe(true);
  });

  it("sayfada sağ panel yoksa aç/kapat düğmesi göstermez", () => {
    renderWithIntl(<Topbar />);
    expect(screen.queryByRole("button", { name: "Sağ paneli aç" })).not.toBeInTheDocument();
  });

  it("sağ panel kaydolunca düğme belirir, panel ayrılınca kapanır", async () => {
    const view = renderWithIntl(
      <>
        <Topbar />
        <InspectorSlot />
        <InspectorPanel title="Seçili ses">içerik</InspectorPanel>
      </>,
    );
    await userEvent.click(await screen.findByRole("button", { name: "Sağ paneli aç" }));
    expect(useUiStore.getState().inspectorOpen).toBe(true);
    // jsdom 1024 px genişlik varsayar: panel masaüstü düzenindeki sağ alana yerleşir.
    const panel = screen.getByRole("complementary", { name: "Ayrıntılar" });
    expect(within(panel).getByRole("heading", { name: "Seçili ses" })).toBeInTheDocument();
    expect(panel).toHaveTextContent("içerik");

    await userEvent.click(within(panel).getByRole("button", { name: "Sağ paneli kapat" }));
    expect(useUiStore.getState().inspectorOpen).toBe(false);

    // Sayfa paneli kaldırınca (başka sayfaya geçiş) panel açık kalmaz ve düğme kaybolur.
    useUiStore.setState({ inspectorOpen: true });
    act(() => view.rerender(<Topbar />));
    expect(screen.queryByRole("button", { name: "Sağ paneli aç" })).not.toBeInTheDocument();
    expect(useUiStore.getState().inspectorOpen).toBe(false);
  });
});
