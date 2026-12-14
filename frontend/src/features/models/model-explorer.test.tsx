import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useSyncExternalStore } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModule from "@/lib/api/client";
import {
  catalogSummaries,
  fictionalDetail,
  toSummary,
  whisperDetail,
  xttsDetail,
} from "@/test/models";
import { renderWithQuery } from "@/test/system";
import { useUiStore } from "@/stores/ui";

const api = vi.hoisted(() => ({ list: vi.fn(), detail: vi.fn(), hubCheck: vi.fn() }));

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof ApiClientModule>();
  return { ...actual, fetchModels: api.list, fetchModel: api.detail, checkModelHub: api.hubCheck };
});

// Gerçek yönlendirici yok: useSearchParams adres çubuğunu, replaceState'i izleyerek okur.
vi.mock("next/navigation", () => {
  const listeners = new Set<() => void>();
  const original = window.history.replaceState.bind(window.history);
  window.history.replaceState = (...args: Parameters<History["replaceState"]>) => {
    original(...args);
    listeners.forEach((l) => l());
  };
  const subscribe = (l: () => void) => {
    listeners.add(l);
    return () => listeners.delete(l);
  };
  return {
    useSearchParams: () =>
      new URLSearchParams(
        useSyncExternalStore(
          subscribe,
          () => window.location.search,
          () => "",
        ),
      ),
  };
});

const { ApiError } = await import("@/lib/api/client");
const { ModelExplorer } = await import("./model-explorer");

const setUrl = (query: string) => window.history.replaceState(null, "", `/models/explore${query}`);
const search = () => new URLSearchParams(window.location.search);
// Panel açıkken (çekmece) sayfa erişilebilirlik ağacından gizlenir; kartlar DOM'dan okunur.
const cards = () => [...document.querySelectorAll("[data-model]")];
function card(key: string): HTMLElement {
  const el = document.querySelector<HTMLElement>(`[data-model="${key}"]`);
  if (!el) throw new Error(`kart yok: ${key}`);
  return el;
}

/** API taklidi: istemci tarafında görev, ticari kullanım ve cihaz filtrelerini uygular. */
function serveCatalog(models = catalogSummaries) {
  api.list.mockImplementation(async (filters: ApiClientModule.ModelFilters = {}) =>
    models.filter((m) => {
      if (filters.task && m.task !== filters.task) return false;
      if (filters.commercial_use && m.license.commercial_use !== filters.commercial_use)
        return false;
      if (filters.device) {
        const accepted = filters.device_status ?? ["verified", "claimed"];
        const device = filters.device;
        if (!m.versions.some((v) => accepted.includes(v.devices[device]))) return false;
      }
      return true;
    }),
  );
}

beforeEach(() => {
  setUrl("");
  serveCatalog();
  api.detail.mockImplementation(async (key: string) => {
    const found = [whisperDetail, xttsDetail, fictionalDetail].find((m) => m.key === key);
    if (!found) throw new ApiError("Model bulunamadı.", 404, "NOT_FOUND", "req-404");
    return found;
  });
  // Dar ekran: sağ panel çekmece (dialog) olarak açılır; masaüstü slotu AppShell'de.
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    },
  );
  useUiStore.setState({ inspectorOpen: false, inspectorMounted: 0 });
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

describe("ModelExplorer", () => {
  it("katalogdaki modelleri lisans, Türkçe desteği ve test durumuyla gösterir", async () => {
    renderWithQuery(<ModelExplorer />);
    await waitFor(() => expect(cards()).toHaveLength(2));
    expect(screen.getByRole("status")).toHaveTextContent("2 model");

    const xtts = card("xtts-v2");
    expect(within(xtts).getByRole("button", { name: "XTTS-v2" })).toBeInTheDocument();
    expect(within(xtts).getByText("Ticari kullanım yasak")).toHaveAttribute(
      "data-value",
      "not_allowed",
    );
    expect(within(xtts).getByText("Türkçe · Resmi")).toBeInTheDocument();
    expect(within(xtts).getByText("BAZ'da test edilmedi")).toBeInTheDocument();
    expect(within(xtts).getByText("Metinden sese")).toBeInTheDocument();
    expect(within(xtts).getByText("2,1 GB")).toBeInTheDocument();

    expect(
      within(card("whisper-large-v3-turbo")).getByText("Ticari kullanım serbest"),
    ).toBeInTheDocument();
  });

  it("doğrulanmış cihazı, yazar beyanını, uzak kodu ve Türkçe yokluğunu ayırt eder", async () => {
    serveCatalog([toSummary(fictionalDetail)]);
    renderWithQuery(<ModelExplorer />);
    const c = await waitFor(() => card("ornek-ayirici"));

    expect(within(c).getByText("Doğrulandı: MPS")).toBeInTheDocument();
    expect(within(c).getByText("Yazara göre: CUDA")).toBeInTheDocument();
    expect(within(c).queryByText("BAZ'da test edilmedi")).not.toBeInTheDocument();
    expect(within(c).getByText("Uzak kod çalıştırır")).toBeInTheDocument();
    expect(within(c).getByText("Türkçe yok")).toBeInTheDocument();
    expect(within(c).getByText("Ticari kullanım belirsiz")).toBeInTheDocument();
    // Kaldırılmış sürüm listede sayılmaz.
    expect(within(c).queryByText(/sürüm/)).not.toBeInTheDocument();
  });

  it("filtreyi adrese yazar ve API'ye iletir", async () => {
    const user = userEvent.setup();
    renderWithQuery(<ModelExplorer />);
    await waitFor(() => expect(cards()).toHaveLength(2));

    await user.selectOptions(screen.getByLabelText("Görev"), "tts");
    await waitFor(() => expect(cards()).toHaveLength(1));
    expect(search().get("task")).toBe("tts");
    expect(api.list).toHaveBeenLastCalledWith({ task: "tts" });

    await user.selectOptions(screen.getByLabelText("Ticari kullanım"), "allowed");
    await waitFor(() => expect(screen.getByText("Eşleşen model yok")).toBeInTheDocument());

    await user.click(screen.getAllByRole("button", { name: "Filtreleri temizle" })[0]!);
    await waitFor(() => expect(cards()).toHaveLength(2));
    expect(window.location.search).toBe("");
  });

  it("dil seçenekleri katalogdan gelir; resmi destek anahtarı dil seçilmeden kapalıdır", async () => {
    const user = userEvent.setup();
    renderWithQuery(<ModelExplorer />);
    await waitFor(() => expect(cards()).toHaveLength(2));

    const official = screen.getByRole("switch", { name: "Yalnızca resmi destek" });
    expect(official).toBeDisabled();
    const language = screen.getByLabelText("Dil");
    expect(within(language).getByRole("option", { name: "Türkçe" })).toBeInTheDocument();
    expect(within(language).getByRole("option", { name: "Çince (Çin)" })).toBeInTheDocument();

    await user.selectOptions(language, "tr");
    await user.click(official);
    await waitFor(() => expect(search().get("language_support")).toBe("official"));
    expect(api.list).toHaveBeenLastCalledWith({ language: "tr", language_support: ["official"] });

    // Dil kaldırılınca bağımlı parametre de kalkar (API 400 verirdi).
    await user.selectOptions(language, "");
    await waitFor(() => expect(window.location.search).toBe(""));
  });

  it("cihaz filtresi test edilmemiş modelleri uyumlu göstermez, açıklama ve seçenek sunar", async () => {
    const user = userEvent.setup();
    renderWithQuery(<ModelExplorer />);
    await waitFor(() => expect(cards()).toHaveLength(2));

    await user.selectOptions(screen.getByLabelText("Cihaz"), "mps");
    expect(await screen.findByText("Bu cihaz için doğrulanmış model yok")).toBeInTheDocument();
    expect(api.list).toHaveBeenLastCalledWith({ device: "mps" });

    await user.click(screen.getByRole("button", { name: "Test edilmemişleri de göster" }));
    await waitFor(() => expect(cards()).toHaveLength(2));
    expect(search().get("device_status")).toBe("verified,claimed,untested");
    expect(screen.getByRole("switch", { name: "Test edilmemişleri de göster" })).toBeChecked();
  });

  it("aramayı kısa bir duraksamadan sonra adrese yazar", async () => {
    const user = userEvent.setup();
    renderWithQuery(<ModelExplorer />);
    await waitFor(() => expect(cards()).toHaveLength(2));

    await user.type(screen.getByLabelText("Ara"), "  xtts ");
    expect(search().get("q")).toBeNull();
    await waitFor(() => expect(search().get("q")).toBe("xtts"));
    expect(api.list).toHaveBeenLastCalledWith({ q: "xtts" });
  });

  it("adresteki filtreleri ve seçili modeli açılışta uygular; geçersiz değerleri atar", async () => {
    setUrl("?task=stt&device_status=untested&model=xtts-v2");
    renderWithQuery(<ModelExplorer />);
    await waitFor(() => expect(cards()).toHaveLength(1));
    expect(api.list).toHaveBeenCalledWith({ task: "stt" });
    expect(screen.getByLabelText("Görev")).toHaveValue("stt");
    expect(useUiStore.getState().inspectorOpen).toBe(true);
    // Çekmece (dar ekran) içinde ayrıntı.
    const panel = await screen.findByRole("dialog");
    expect(await within(panel).findByRole("heading", { name: "XTTS-v2" })).toBeInTheDocument();
  });

  it("kart seçilince ayrıntı paneli açılır: lisans kaynağı, cihazlar, diller, dosyalar", async () => {
    const user = userEvent.setup();
    renderWithQuery(<ModelExplorer />);
    await waitFor(() => expect(cards()).toHaveLength(2));

    await user.click(screen.getByRole("button", { name: "XTTS-v2" }));
    expect(search().get("model")).toBe("xtts-v2");
    const panel = await screen.findByRole("dialog");
    await within(panel).findByRole("heading", { name: "XTTS-v2" });

    expect(within(panel).getByText("Coqui Public Model License 1.0.0")).toBeInTheDocument();
    expect(within(panel).getByText("Ticari kullanım yasak")).toBeInTheDocument();
    expect(within(panel).getAllByText(/14 Aralık 2026 tarihinde kontrol edildi/)).toHaveLength(2);
    const licenseLink = within(panel).getByRole("link", { name: /Lisans metni/ });
    expect(licenseLink).toHaveAttribute("href", "https://coqui.ai/cpml");
    expect(licenseLink).toHaveAttribute("rel", "noopener noreferrer");
    expect(within(panel).getByRole("link", { name: /coqui\/XTTS-v2/ })).toHaveAttribute(
      "href",
      "https://huggingface.co/coqui/XTTS-v2/tree/6c2b0d75eae4b7047358e3b6bd9325f857d43f77",
    );
    for (const device of ["mps", "mlx", "cuda", "cpu"]) {
      const row = panel.querySelector(`[data-device=${device}]`) as HTMLElement;
      expect(within(row).getByText("Test edilmedi")).toBeInTheDocument();
    }
    expect(within(panel).getByText("Çince (Çin)")).toBeInTheDocument();
    expect(within(panel).getByText("model.pth")).toBeInTheDocument();
    expect(within(panel).getByText("Sağlama toplamı yok")).toBeInTheDocument(); // config.json
    expect(within(panel).getByText("registry/catalog/xtts-v2.yaml")).toBeInTheDocument();
  });

  it("kaldırılmış sürümü etkin sürümün ardından işaretli gösterir", async () => {
    serveCatalog([toSummary(fictionalDetail)]);
    setUrl("?model=ornek-ayirici");
    renderWithQuery(<ModelExplorer />);
    const panel = await screen.findByRole("dialog");
    await within(panel).findByRole("heading", { name: "Örnek Ayırıcı" });

    const versions = [...panel.querySelectorAll("[data-version]")].map((v) =>
      v.getAttribute("data-version"),
    );
    expect(versions).toEqual(["v2", "v1"]);
    const removed = panel.querySelector("[data-version=v1]") as HTMLElement;
    expect(within(removed).getByText("Katalogdan kaldırıldı")).toBeInTheDocument();
    expect(
      within(panel).getByText("Model deposundaki Python kodunu çalıştırır"),
    ).toBeInTheDocument();
    expect(within(panel).getAllByText("Dil listesinin kaynağı katalogda yok.")).toHaveLength(2);
  });

  it("olmayan model için tekrar dene sunmadan bulunamadı der", async () => {
    setUrl("?model=yok");
    renderWithQuery(<ModelExplorer />);
    const panel = await screen.findByRole("dialog");
    expect(
      await within(panel).findByText("Bu model katalogda yok. Adres eski olabilir."),
    ).toBeInTheDocument();
    expect(within(panel).queryByRole("button", { name: "Tekrar dene" })).not.toBeInTheDocument();
    expect(api.detail).toHaveBeenCalledTimes(1);
  });

  it("katalog boşsa filtre yokken bunu açıkça söyler", async () => {
    serveCatalog([]);
    renderWithQuery(<ModelExplorer />);
    expect(await screen.findByText("Katalog boş")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Filtreleri temizle" })).not.toBeInTheDocument();
  });

  it("API hatasında mesajı ve istek kimliğini gösterir, tekrar denenebilir", async () => {
    const user = userEvent.setup();
    api.list.mockRejectedValue(
      new ApiError("Veritabanına ulaşılamıyor.", 503, "SERVICE_UNAVAILABLE", "req-9"),
    );
    renderWithQuery(<ModelExplorer />);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Katalog yüklenemedi");
    expect(alert).toHaveTextContent("Veritabanına ulaşılamıyor.");
    expect(alert).toHaveTextContent("req-9");

    serveCatalog();
    await act(() => user.click(within(alert).getByRole("button", { name: "Tekrar dene" })));
    await waitFor(() => expect(cards()).toHaveLength(2));
  });

  it("İngilizce arayüzde açıklama ve dil adları İngilizcedir", async () => {
    renderWithQuery(<ModelExplorer />, { locale: "en" });
    await waitFor(() => expect(cards()).toHaveLength(2));
    expect(screen.getByText(/Generates speech in 17 languages/)).toBeInTheDocument();
    expect(within(card("xtts-v2")).getByText("Turkish · Official")).toBeInTheDocument();
    expect(
      within(screen.getByLabelText("Language")).getByRole("option", { name: "Turkish" }),
    ).toBeInTheDocument();
  });

  describe("Hugging Face karşılaştırması", () => {
    it("hiç kontrol edilmemiş sürüm için bunu söyler; karşılaştırma sonucu panele yazılır", async () => {
      const user = userEvent.setup();
      api.hubCheck.mockResolvedValue({
        ...xttsDetail,
        versions: [
          {
            ...xttsDetail.versions[0]!,
            hub: {
              status: "verified",
              stale: false,
              checked_at: new Date().toISOString(),
              last_attempt_at: new Date().toISOString(),
              issues: [],
              gated: "none",
              downloads: 4_334_955,
              license: "other",
            },
          },
        ],
      });
      setUrl("?model=xtts-v2");
      renderWithQuery(<ModelExplorer />);
      const panel = await screen.findByRole("dialog");
      await within(panel).findByRole("heading", { name: "XTTS-v2" });
      expect(within(panel).getByText("Kontrol edilmedi")).toBeInTheDocument();

      await user.click(within(panel).getByRole("button", { name: "Hugging Face ile karşılaştır" }));
      expect(api.hubCheck).toHaveBeenCalledWith("xtts-v2");
      expect(await within(panel).findByText("Hub ile uyuşuyor")).toBeInTheDocument();
      expect(within(panel).getByText("4.334.955")).toBeInTheDocument();
      expect(within(panel).getByText("Herkese açık")).toBeInTheDocument();
      // "other" etiketi karşılaştırılamaz: uyuşmazlık uyarısı yok.
      expect(within(panel).queryByText(/Katalogdaki lisansla uyuşmuyor/)).not.toBeInTheDocument();
    });

    it("farkları, erişim onayını, lisans uyuşmazlığını ve son hatayı gösterir", async () => {
      serveCatalog([toSummary(fictionalDetail)]);
      setUrl("?model=ornek-ayirici");
      renderWithQuery(<ModelExplorer />);
      const panel = await screen.findByRole("dialog");
      const v2 = (await waitFor(() => {
        const el = panel.querySelector("[data-version=v2]");
        if (!el) throw new Error("v2 yok");
        return el;
      })) as HTMLElement;

      expect(within(v2).getByText("Hub ile uyuşmuyor")).toBeInTheDocument();
      const issues = within(v2).getByRole("list", { name: "Farklar" });
      expect(issues).toHaveTextContent("model.bin — boyut farklı");
      expect(issues).toHaveTextContent("Katalog 350 MB · Hub 351 MB");
      expect(within(v2).getByText("Yazar onayı gerekiyor")).toBeInTheDocument();
      expect(within(v2).getByText(/Katalogdaki lisansla uyuşmuyor/)).toBeInTheDocument();
      expect(within(v2).getByRole("note")).toHaveTextContent("hub HTTP 429: Too many requests");
      // Kaldırılmış ve hiç kontrol edilmemiş sürümde Hub bölümü yok.
      const v1 = panel.querySelector("[data-version=v1]") as HTMLElement;
      expect(v1.querySelector("[data-hub]")).toBeNull();
    });

    it("eski sonucu, ne dediğinden bağımsız olarak eski diye gösterir", async () => {
      api.detail.mockResolvedValue({
        ...whisperDetail,
        versions: [
          {
            ...whisperDetail.versions[0]!,
            hub: { ...whisperDetail.versions[0]!.hub!, stale: true },
          },
        ],
      });
      setUrl("?model=whisper-large-v3-turbo");
      renderWithQuery(<ModelExplorer />);
      const panel = await screen.findByRole("dialog");
      expect(await within(panel).findByText("Sonuç eski")).toBeInTheDocument();
      expect(within(panel).queryByText("Hub ile uyuşuyor")).not.toBeInTheDocument();
    });

    it("istek başarısız olursa nedenini duyurur, düğme yeniden kullanılabilir", async () => {
      const user = userEvent.setup();
      api.hubCheck.mockRejectedValue(
        new ApiError("Model kataloğu okunamadı.", 503, "SERVICE_UNAVAILABLE"),
      );
      setUrl("?model=xtts-v2");
      renderWithQuery(<ModelExplorer />);
      const panel = await screen.findByRole("dialog");
      const button = await within(panel).findByRole("button", {
        name: "Hugging Face ile karşılaştır",
      });
      await user.click(button);
      expect(
        await within(panel).findByText("Karşılaştırma yapılamadı: Model kataloğu okunamadı."),
      ).toBeInTheDocument();
      expect(button).toBeEnabled();
    });
  });
});
