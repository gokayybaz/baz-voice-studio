import type { ReactNode } from "react";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModule from "@/lib/api/client";
import type { ModelDetail, ModelDownload, ModelInstallation } from "@/lib/api/client";
import { downloadOf, installationOf, whisperDetail, withLicenseAccepted } from "@/test/models";
import { FakeEventSource, renderWithQuery } from "@/test/system";

const api = vi.hoisted(() => ({
  detail: vi.fn(),
  list: vi.fn(),
  start: vi.fn(),
  retry: vi.fn(),
  remove: vi.fn(),
}));

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof ApiClientModule>();
  return {
    ...actual,
    fetchModel: api.detail,
    fetchInstallations: api.list,
    startModelInstall: api.start,
    retryInstallation: api.retry,
    removeInstallation: api.remove,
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
const { ModelDetailPanel } = await import("./model-detail");
const { InstalledList } = await import("./installed-list");
const { applyInstallation, modelKeys } = await import("./queries");

const KEY = whisperDetail.key;
const VERSION = whisperDetail.versions[0]!.version;

function detailWith(download?: ModelDownload, installation?: ModelInstallation): ModelDetail {
  const [v] = whisperDetail.versions;
  return withLicenseAccepted({
    ...whisperDetail,
    versions: [
      { ...v!, ...(download ? { download } : {}), ...(installation ? { installation } : {}) },
    ],
  });
}

async function setup(download?: ModelDownload, installation?: ModelInstallation) {
  api.detail.mockResolvedValue(detailWith(download, installation));
  const utils = renderWithQuery(<ModelDetailPanel modelKey={KEY} />);
  await screen.findByRole("heading", { name: whisperDetail.name, level: 2 }).catch(() => null);
  await waitFor(() => expect(document.querySelector("article")).not.toBeNull());
  return utils;
}

/** Ayrıntıdaki başlıklı blok (section). */
const blockOf = (title: string) =>
  screen.queryByRole("heading", { name: title, level: 4 })?.closest("section") ?? null;
const installBlock = () => blockOf("Kurulum");
const findInstallBlock = async () => {
  await waitFor(() => expect(installBlock()).not.toBeNull());
  return installBlock()!;
};

beforeEach(() => {
  vi.stubGlobal("EventSource", FakeEventSource);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

describe("InstallSection", () => {
  it("doğrulanmamış ya da süren indirmede kurulum bloğu yok", async () => {
    await setup(downloadOf("downloading"));
    expect(installBlock()).toBeNull();
    expect(screen.queryByRole("button", { name: "Kur" })).not.toBeInTheDocument();
  });

  it("doğrulanmış indirmede Kur düğmesi; başlatınca adımlar görünür", async () => {
    const user = userEvent.setup();
    api.start.mockResolvedValue(installationOf("installing", { phase: "environment" }));
    await setup(downloadOf("completed"));
    const block = await findInstallBlock();
    expect(within(block).getByText(/izole bir Python ortamına/)).toBeInTheDocument();

    await user.click(within(block).getByRole("button", { name: "Kur" }));
    expect(api.start).toHaveBeenCalledWith(KEY, VERSION);
    const steps = await screen.findByRole("list", { name: "Kurulum adımları" });
    const current = within(steps).getByText("Python ortamı kuruluyor").closest("li");
    expect(current).toHaveAttribute("aria-current", "step");
    expect(within(steps).getByText("Duman testi").closest("li")).toHaveAttribute(
      "data-state",
      "todo",
    );
    // Kurulum varken indirme bloğu gizlenir.
    expect(blockOf("İndirme")).toBeNull();
  });

  it("kurulum hatası (indirme gerekli) okunur biçimde gösterilir", async () => {
    const user = userEvent.setup();
    api.start.mockRejectedValue(
      new ApiError("Kurmak için önce sürümü indirip doğrulayın.", 409, "DOWNLOAD_REQUIRED"),
    );
    await setup(downloadOf("completed"));
    await user.click(await screen.findByRole("button", { name: "Kur" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "İşlem yapılamadı: Kurmak için önce sürümü indirip doğrulayın.",
    );
  });

  it("kurulu sürüm: Python, ana paketler, MPS ve duman testi; onaylayınca kaldırılır", async () => {
    const user = userEvent.setup();
    api.remove.mockResolvedValue(undefined);
    await setup(undefined, installationOf("installed"));
    const block = await findInstallBlock();
    expect(within(block).getByText("Kurulu")).toBeInTheDocument();
    expect(within(block).getByText("3.12.13")).toBeInTheDocument();
    expect(within(block).getByText(/torch 2\.15\.0 · transformers 5\.27\.1/)).toBeInTheDocument();
    expect(within(block).getByText("(toplam 3 paket)")).toBeInTheDocument();
    expect(within(block).getByText("MPS: var · CUDA: yok")).toBeInTheDocument();
    const smoke = within(block).getByRole("list", { name: "Duman testi" });
    expect(within(smoke).getAllByText(/geçti/)).toHaveLength(2);
    expect(blockOf("İndirme")).toBeNull();

    api.detail.mockResolvedValue(detailWith());
    await user.click(within(block).getByRole("button", { name: "Kaldır" }));
    const dialog = await screen.findByRole("dialog", { name: "Kurulum kaldırılsın mı?" });
    expect(dialog).toHaveTextContent(/yeniden indirmeniz gerekir/);
    await user.click(within(dialog).getByRole("button", { name: "Kaldır" }));
    expect(api.remove).toHaveBeenCalledWith(installationOf("installed").id);
    await waitFor(() => expect(installBlock()).toBeNull());
    await waitFor(() => expect(blockOf("İndirme")).not.toBeNull());
  });

  it("başarısız kurulum: neden, başarısız kontrol ayrıntısı; yeniden denenebilir", async () => {
    const user = userEvent.setup();
    api.retry.mockResolvedValue(installationOf("pending", { attempt: 2 } as never));
    await setup(downloadOf("completed"), installationOf("failed"));
    const block = await findInstallBlock();
    expect(within(block).getByText("Başarısız")).toBeInTheDocument();
    expect(within(block).getByRole("note")).toHaveTextContent("duman testi geçmedi");
    expect(within(block).getByText("OSError: config.json okunamadı")).toBeInTheDocument();
    expect(within(block).getByText(/geçmedi$/, { selector: "span" })).toBeInTheDocument();

    await user.click(within(block).getByRole("button", { name: "Yeniden dene" }));
    expect(api.retry).toHaveBeenCalled();
    expect(await within(block).findByText("Sırada")).toBeInTheDocument();
  });

  it("canlı olaylar adımı ilerletir; kurulunca indirme sürümden kalkar", async () => {
    const { client } = await setup(
      downloadOf("completed"),
      installationOf("installing", { phase: "environment" }),
    );
    act(() => {
      FakeEventSource.last?.emit("model.installation.updated", {
        id: "e1",
        type: "model.installation.updated",
        source: "worker",
        time: "2026-12-15T10:07:00Z",
        data: installationOf("installing", {
          phase: "finalize",
          updated_at: "2026-12-15T10:07:00Z",
        }),
      });
    });
    await waitFor(() =>
      expect(screen.getByText("Dosyalar yerleştiriliyor").closest("li")).toHaveAttribute(
        "aria-current",
        "step",
      ),
    );
    expect(screen.getByText("Duman testi").closest("li")).toHaveAttribute("data-state", "done");

    act(() => {
      FakeEventSource.last?.emit("model.installation.updated", {
        id: "e2",
        type: "model.installation.updated",
        source: "worker",
        time: "2026-12-15T10:08:00Z",
        data: installationOf("installed", { updated_at: "2026-12-15T10:08:00Z" }),
      });
    });
    expect(await screen.findByText("Kurulu")).toBeInTheDocument();
    const version = client.getQueryData<ModelDetail>(modelKeys.detail(KEY))?.versions[0];
    expect(version?.download).toBeUndefined();
  });
});

describe("applyInstallation", () => {
  it("eski olay yenisini ezmez; liste güncellenir, kaldırılan çıkar", async () => {
    api.list.mockResolvedValue([
      installationOf("installing", { updated_at: "2026-12-15T10:07:00Z" }),
    ]);
    const { client } = renderWithQuery(<InstalledList />);
    await screen.findByText("Kuruluyor");
    act(() =>
      applyInstallation(client, installationOf("pending", { updated_at: "2026-12-15T10:06:00Z" })),
    );
    // Bildirim bir sonraki tick'te çizilir: önbellek doğrudan denetlenir.
    const cached = () => client.getQueryData<ModelInstallation[]>(modelKeys.installations);
    expect(cached()?.[0]?.status).toBe("installing");
    await new Promise((r) => setTimeout(r, 10));
    expect(screen.getByText("Kuruluyor")).toBeInTheDocument();
    act(() =>
      applyInstallation(
        client,
        installationOf("installed", { updated_at: "2026-12-15T10:09:00Z" }),
      ),
    );
    expect(await screen.findByText("Kurulu")).toBeInTheDocument();
    act(() => applyInstallation(client, installationOf("installed"), true));
    expect(await screen.findByText("Henüz kurulu model yok")).toBeInTheDocument();
  });
});

describe("InstalledList", () => {
  it("kurulumları ortam özetiyle listeler ve ayrıntıya bağlar", async () => {
    api.list.mockResolvedValue([
      installationOf("installed"),
      installationOf("failed", {
        id: "01a27700-0000-7000-8000-0000000000e2",
        model_name: "XTTS-v2",
        version: "v2.0",
        model_key: "xtts-v2",
      }),
    ]);
    renderWithQuery(<InstalledList />);
    const list = await screen.findByRole("list", { name: "Kurulumlar" });
    const items = within(list).getAllByRole("listitem");
    expect(items).toHaveLength(2);
    expect(within(items[0]!).getByText("Kurulu")).toBeInTheDocument();
    expect(within(items[0]!).getByText("MPS: var · CUDA: yok")).toBeInTheDocument();
    expect(within(items[0]!).getByRole("link", { name: "Ayrıntı" })).toHaveAttribute(
      "href",
      "/models/explore?model=whisper-large-v3-turbo",
    );
    expect(within(items[1]!).getByRole("note")).toHaveTextContent("duman testi geçmedi");
  });

  it("boşken Model Kaşifi'ne yönlendirir; hata yeniden denenebilir", async () => {
    api.list.mockResolvedValueOnce([]);
    const { unmount } = renderWithQuery(<InstalledList />);
    expect(await screen.findByText("Henüz kurulu model yok")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Model Kaşifi'ne git" })).toHaveAttribute(
      "href",
      "/models/explore",
    );
    unmount();

    api.list.mockRejectedValue(new ApiError("API'ye ulaşılamıyor", 0, "NETWORK_ERROR"));
    renderWithQuery(<InstalledList />);
    expect(await screen.findByRole("alert")).toHaveTextContent("Kurulumlar alınamadı");
  });
});
