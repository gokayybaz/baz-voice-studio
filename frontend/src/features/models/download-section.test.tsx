import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModule from "@/lib/api/client";
import type { ModelDetail, ModelDownload } from "@/lib/api/client";
import { downloadOf, whisperDetail } from "@/test/models";
import { FakeEventSource, renderWithQuery } from "@/test/system";

const api = vi.hoisted(() => ({
  detail: vi.fn(),
  start: vi.fn(),
  change: vi.fn(),
  remove: vi.fn(),
}));

vi.mock("@/lib/api/client", async (importOriginal) => {
  const actual = await importOriginal<typeof ApiClientModule>();
  return {
    ...actual,
    fetchModel: api.detail,
    startModelDownload: api.start,
    changeDownload: api.change,
    deleteDownload: api.remove,
  };
});

const { ApiError } = await import("@/lib/api/client");
const { DownloadSection } = await import("./download-section");
const { applyDownload, modelKeys, useModel } = await import("./queries");

const KEY = whisperDetail.key;
const VERSION = whisperDetail.versions[0]!.version;

function Harness() {
  const { data } = useModel(KEY);
  const version = data?.versions[0];
  return version ? <DownloadSection modelKey={KEY} version={version} /> : null;
}

function withDownload(download?: ModelDownload): ModelDetail {
  const [v] = whisperDetail.versions;
  return { ...whisperDetail, versions: [{ ...v!, ...(download ? { download } : {}) }] };
}

async function setup(download?: ModelDownload) {
  api.detail.mockResolvedValue(withDownload(download));
  const utils = renderWithQuery(<Harness />);
  if (download) {
    await waitFor(() => expect(document.querySelector("[data-download]")).not.toBeNull());
  } else {
    await screen.findByText(/Katalogdaki dosyalar/);
  }
  return utils;
}

beforeEach(() => {
  vi.stubGlobal("EventSource", FakeEventSource);
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

describe("DownloadSection", () => {
  it("indirme yokken boyutuyla indirme düğmesi; başlatınca kuyruktaki indirme görünür", async () => {
    const user = userEvent.setup();
    api.start.mockResolvedValue(downloadOf("pending", { bytes_done: 0 }));
    await setup();
    expect(screen.getByText(/SHA-256\) henüz doğrulanmıyor/)).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "İndir (1,6 GB)" }));
    expect(api.start).toHaveBeenCalledWith(KEY, VERSION);
    expect(await screen.findByText("Sırada")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Duraklat" })).toBeEnabled();
  });

  it("inen indirme: ilerleme, hız, kalan süre ve inen dosya; duraklatılabilir", async () => {
    const user = userEvent.setup();
    const running = downloadOf("downloading");
    api.change.mockResolvedValue(
      // Hız alanı dolu gelse bile (eski bir olay) duraklatılmış indirmede gösterilmez.
      downloadOf("paused", { speed_bps: 8_000_000, current_file: "model.safetensors" }),
    );
    await setup(running);

    const bar = screen.getByRole("progressbar", { name: "İndirme ilerlemesi" });
    expect(bar).toHaveAttribute("aria-valuenow", "25");
    expect(bar).toHaveAttribute("aria-valuetext", "%25 indirildi");
    expect(screen.getByText(/406 MB \/ 1,6 GB/)).toBeInTheDocument();
    expect(screen.getByText(/^8,0 MB\/sn · yaklaşık 2 dk\. 32 sn\. kaldı$/)).toBeInTheDocument();
    expect(screen.getByText("model.safetensors")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Duraklat" }));
    expect(api.change).toHaveBeenCalledWith(running.id, "pause");
    expect(await screen.findByText("Duraklatıldı")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Devam et" })).toBeInTheDocument();
    // Duraklatılmışken hız ve inen dosya gösterilmez.
    expect(screen.queryByText(/MB\/sn/)).not.toBeInTheDocument();
    expect(screen.queryByText("model.safetensors")).not.toBeInTheDocument();
  });

  it("başarısız indirme nedenini gösterir; yeniden denenebilir", async () => {
    const user = userEvent.setup();
    const failed = downloadOf("failed", { error: "model.safetensors: boyut uyuşmuyor" });
    api.change.mockResolvedValue(downloadOf("pending"));
    await setup(failed);
    expect(screen.getByRole("note")).toHaveTextContent("boyut uyuşmuyor");
    await user.click(screen.getByRole("button", { name: "Yeniden dene" }));
    expect(api.change).toHaveBeenCalledWith(failed.id, "resume");
    expect(await screen.findByText("Sırada")).toBeInTheDocument();
  });

  it("iptal onay ister; vazgeçilirse hiçbir şey olmaz, onaylanınca indirme kalkar", async () => {
    const user = userEvent.setup();
    const paused = downloadOf("paused");
    api.change.mockResolvedValue(downloadOf("cancelled", { finished_at: "2026-12-15T10:05:00Z" }));
    await setup(paused);

    await user.click(screen.getByRole("button", { name: "İptal et" }));
    let dialog = await screen.findByRole("dialog", { name: "İndirme iptal edilsin mi?" });
    await user.click(within(dialog).getByRole("button", { name: "Vazgeç" }));
    expect(api.change).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "İptal et" }));
    dialog = await screen.findByRole("dialog", { name: "İndirme iptal edilsin mi?" });
    await user.click(within(dialog).getByRole("button", { name: "İptal et ve sil" }));
    expect(api.change).toHaveBeenCalledWith(paused.id, "cancel");
    expect(await screen.findByRole("button", { name: "İndir (1,6 GB)" })).toBeInTheDocument();
  });

  it("tamamlanan indirme doğrulanmadığını söyler; dosyalar onayla silinir", async () => {
    const user = userEvent.setup();
    const done = downloadOf("completed", {
      bytes_done: 1622443339,
      finished_at: "2026-12-15T10:05:00Z",
      speed_bps: undefined,
      current_file: undefined,
    });
    api.remove.mockResolvedValue(undefined);
    await setup(done);
    expect(screen.getByText("İndirildi")).toBeInTheDocument();
    expect(screen.getByText(/SHA-256 doğrulaması ve kurulum henüz yapılmadı/)).toBeInTheDocument();
    expect(screen.queryByRole("progressbar")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "İptal et" })).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Dosyaları sil" }));
    const dialog = await screen.findByRole("dialog", { name: "İndirilen dosyalar silinsin mi?" });
    await user.click(within(dialog).getByRole("button", { name: "Sil" }));
    expect(api.remove).toHaveBeenCalledWith(done.id);
    expect(await screen.findByRole("button", { name: "İndir (1,6 GB)" })).toBeInTheDocument();
  });

  it("işlem başarısızsa nedenini duyurur", async () => {
    const user = userEvent.setup();
    api.start.mockRejectedValue(
      new ApiError("Bu sürüm için zaten bir indirme var.", 409, "CONFLICT"),
    );
    await setup();
    await user.click(screen.getByRole("button", { name: "İndir (1,6 GB)" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "İşlem yapılamadı: Bu sürüm için zaten bir indirme var.",
    );
  });

  it("canlı olaylar (SSE) ilerlemeyi günceller", async () => {
    await setup(downloadOf("downloading"));
    act(() => {
      FakeEventSource.last?.emit("model.download.updated", {
        id: "e1",
        type: "model.download.updated",
        source: "worker",
        time: "2026-12-15T10:00:02Z",
        data: downloadOf("downloading", {
          bytes_done: 811_221_669,
          updated_at: "2026-12-15T10:00:02Z",
        }),
      });
    });
    await waitFor(() =>
      expect(screen.getByRole("progressbar")).toHaveAttribute("aria-valuenow", "50"),
    );
  });
});

describe("applyDownload", () => {
  it("eski olay yenisinin üzerine yazmaz; iptal edilen indirme sürümden kalkar", async () => {
    const { client } = await setup(
      downloadOf("downloading", { updated_at: "2026-12-15T10:00:05Z" }),
    );
    const current = () =>
      client.getQueryData<ModelDetail>(modelKeys.detail(KEY))?.versions[0]?.download;

    act(() =>
      applyDownload(
        client,
        KEY,
        VERSION,
        downloadOf("downloading", { bytes_done: 1, updated_at: "2026-12-15T10:00:01Z" }),
      ),
    );
    expect(current()?.bytes_done).toBe(405_610_834);

    // Başka bir indirmenin iptali mevcut olanı silmez.
    act(() =>
      applyDownload(
        client,
        KEY,
        VERSION,
        downloadOf("cancelled", { id: "01a276eb-0000-7000-8000-00000000ffff" }),
      ),
    );
    expect(current()).toBeDefined();

    act(() =>
      applyDownload(
        client,
        KEY,
        VERSION,
        downloadOf("cancelled", { updated_at: "2026-12-15T10:00:09Z" }),
      ),
    );
    expect(current()).toBeUndefined();
    // Önbellekte olmayan model için bir şey yapmaz.
    act(() => applyDownload(client, "yok", VERSION, downloadOf("downloading")));
    expect(client.getQueryData(modelKeys.detail("yok"))).toBeUndefined();
  });
});
