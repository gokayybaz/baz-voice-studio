import type { Page } from "@playwright/test";

import tr from "../../src/i18n/messages/tr.json" with { type: "json" };
import { expect, test } from "../fixtures";

/**
 * Gerçek yığın: PostgreSQL, Redis, API, AI engine. Hiçbir yanıt taklit edilmez;
 * değerler makineden makineye değişir, bu yüzden biçim ve tutarlılık doğrulanır.
 */
const API = "http://127.0.0.1:8410/api/v1";

const card = (page: Page, name: string) =>
  page.locator("[data-slot=card]", { has: page.getByRole("heading", { name }) });

test.use({ apiMode: "live" });

test("API sözleşmedeki uçları gerçek veriyle yanıtlar", async ({ request }) => {
  const health = await request.get(`${API}/system/health`);
  expect(health.status()).toBe(200);
  const checks = (await health.json()).data.checks as { name: string; status: string }[];
  expect(Object.fromEntries(checks.map((c) => [c.name, c.status]))).toMatchObject({
    postgres: "ok",
    redis: "ok",
    engine: "ok",
  });

  const engine = (await (await request.get(`${API}/system/engine`)).json()).data;
  expect(engine.status).toBe("ok");
  expect(["mps", "mlx", "cuda", "cpu"]).toContain(engine.preferred_device);

  const activity = (await (await request.get(`${API}/system/activity?limit=5`)).json()).data;
  expect(activity[0]?.code).toBe("api.started");

  expect((await request.get(`${API}/system/activity?limit=0`)).status()).toBe(400);
});

test("Model kataloğu açılışta senkronlanmış ve filtrelenebilir", async ({ request }) => {
  type Summary = { key: string; task: string };
  const keys = async (query: string) => {
    const res = await request.get(`${API}/models${query}`);
    expect(res.status()).toBe(200);
    return ((await res.json()).data as Summary[]).map((m) => m.key);
  };

  // Repodaki katalog (registry/catalog) — taklit yok, gerçek senkron sonucu.
  expect(await keys("")).toEqual(["whisper-large-v3-turbo", "xtts-v2"]);
  expect(await keys("?task=stt")).toEqual(["whisper-large-v3-turbo"]);
  expect(await keys("?language=tr&language_support=official")).toHaveLength(2);
  // Hiçbir model BAZ'da test edilmedi: cihaz filtresi "uyumlu" model uydurmaz.
  expect(await keys("?device=mps")).toEqual([]);

  const xtts = (await (await request.get(`${API}/models/xtts-v2`)).json()).data;
  expect(xtts.license.commercial_use).toBe("not_allowed");
  expect(xtts.versions[0].source.revision).toMatch(/^[0-9a-f]{40}$/);
  expect((await request.get(`${API}/models/yok`)).status()).toBe(404);
});

test("Genel Bakış gerçek sistem verisini gösterir", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(tr.app.name);

  const status = card(page, "Sistem");
  await expect(status.getByRole("list", { name: tr.system.services.title })).toContainText(
    "PostgreSQL",
  );
  await expect(status.getByText(tr.system.status.apiUnreachable)).toHaveCount(0);

  // CPU kullanımı ilk ölçümde yoktur; canlı akışla birkaç saniye içinde gelir.
  const resources = card(page, "Kaynaklar");
  await expect(resources.getByRole("progressbar").first()).toBeVisible({ timeout: 15_000 });
  await expect(resources.getByText(tr.system.live.open)).toBeVisible({ timeout: 15_000 });

  await expect(
    card(page, tr.overview.activity.title)
      .getByText(tr.overview.activity.codes.api.started)
      .first(),
  ).toBeVisible();
});

test("Donanım İzleme ölçümleri ve engine cihazlarını gösterir", async ({ page }) => {
  await page.goto("/system/hardware");
  const memory = card(page, "Bellek");
  await expect(memory.getByText(/^\d+,\d GB \/ \d+,\d GB$/)).toBeVisible();

  const engine = card(page, "AI Engine");
  await expect(engine.getByText(tr.system.engine.preferred)).toBeVisible();
  // CPU her platformda kullanılabilir. Linux'ta aynı zamanda tercih edilen cihazdır
  // ("cpu" rozette de geçer), bu yüzden cihaz listesindeki öğe aranır.
  const cpuBackend = engine
    .getByRole("listitem")
    .filter({ has: page.getByText("cpu", { exact: true }) });
  await expect(cpuBackend).toHaveCount(1);
  await expect(cpuBackend).toContainText(tr.system.engine.available);

  // GPU: ya ölçülmüş bir değer ya da "Ölçülemiyor" + neden — boş değil.
  const gpu = card(page, "GPU");
  await expect(gpu.getByText(/Ölçülemiyor|%/).first()).toBeVisible();
});

test("Model Kaşifi gerçek katalogu ve ayrıntıyı gösterir", async ({ page }) => {
  await page.goto("/models/explore?model=xtts-v2");
  await expect(page.locator("[data-model]")).toHaveCount(2);
  await expect(
    page.locator('[data-model="xtts-v2"]').getByText(tr.models.commercial.not_allowed),
  ).toBeVisible();
  const panel = page.getByRole("complementary", { name: tr.shell.inspector });
  await expect(panel.getByText(/^[0-9a-f]{40}$/)).toBeVisible();

  await page.goto("/models/explore?device=mps");
  await expect(page.getByText(tr.models.empty.deviceTitle)).toBeVisible();
});

test("Hugging Face kontrolü çalışır; Hub'a ulaşılamasa da sonuç kaydedilir", async ({
  request,
}) => {
  // Ağ erişimi CI'da garanti değil: ya tamamlanmış bir sonuç ya da kayıtlı bir hata beklenir.
  const res = await request.post(`${API}/models/xtts-v2/hub-check`);
  expect(res.status()).toBe(200);
  const hub = (await res.json()).data.versions.find(
    (v: { catalog_status: string }) => v.catalog_status === "active",
  ).hub as { status?: string; last_error?: string; stale: boolean };
  expect(hub.status !== undefined || hub.last_error !== undefined).toBe(true);
  if (hub.status) expect(hub.status).toBe("verified"); // repodaki katalog Hub ile uyuşuyor
  expect(hub.stale).toBe(false);
});

test("lisans kabul edilmeden indirilmez; kabulden sonra başlar, duraklatılır, iptal edilir", async ({
  request,
}) => {
  // Önceki çalıştırmadan kalan kabul geri alınır (kabul yokken de 204).
  expect((await request.delete(`${API}/models/xtts-v2/license-acceptance`)).status()).toBe(204);
  const refused = await request.post(`${API}/models/xtts-v2/versions/v2.0/download`);
  expect(refused.status()).toBe(409);
  expect((await refused.json()).error.code).toBe("LICENSE_NOT_ACCEPTED");

  const accepted = await request.put(`${API}/models/xtts-v2/license-acceptance`);
  expect(accepted.status()).toBe(200);
  expect((await accepted.json()).data.license_id).toBe("LicenseRef-CPML");
  const withAcceptance = (await (await request.get(`${API}/models/xtts-v2`)).json()).data;
  expect(withAcceptance.license_acceptance.license_id).toBe("LicenseRef-CPML");

  // Ağ erişimi CI'da garanti değil: akış Hub'a ulaşılsa da ulaşılamasa da aynı sonuçlanmalı.
  const started = await request.post(`${API}/models/xtts-v2/versions/v2.0/download`);
  expect(started.status()).toBe(202);
  const { id, status, bytes_total } = (await started.json()).data;
  expect(["pending", "downloading"]).toContain(status);
  expect(bytes_total).toBeGreaterThan(1_000_000_000);

  // Aynı sürüm için ikinci indirme reddedilir.
  expect((await request.post(`${API}/models/xtts-v2/versions/v2.0/download`)).status()).toBe(409);

  // Doğrulanmamış (süren) indirme kurulamaz.
  const notReady = await request.post(`${API}/models/xtts-v2/versions/v2.0/install`);
  expect(notReady.status()).toBe(409);
  expect((await notReady.json()).error.code).toBe("DOWNLOAD_REQUIRED");

  const paused = await request.post(`${API}/downloads/${id}/pause`);
  // Hub'a ulaşılamadıysa indirme bu arada başarısız olmuş olabilir: duraklatılamaz (409).
  expect([200, 409]).toContain(paused.status());

  const cancelled = await request.post(`${API}/downloads/${id}/cancel`);
  expect(cancelled.status()).toBe(200);
  expect((await cancelled.json()).data.status).toBe("cancelled");

  // İptal edilen varsayılan listede yok, geçmişte var; ayrıntıda sürümde indirme yok.
  const list = (await (await request.get(`${API}/downloads`)).json()).data as { id: string }[];
  expect(list.some((d) => d.id === id)).toBe(false);
  const all = (await (await request.get(`${API}/downloads?include_cancelled=true`)).json())
    .data as { id: string }[];
  expect(all.some((d) => d.id === id)).toBe(true);
  const detail = (await (await request.get(`${API}/models/xtts-v2`)).json()).data;
  expect(
    detail.versions.find((v: { version: string }) => v.version === "v2.0").download,
  ).toBeUndefined();

  // Kabul geri alınır; ayrıntıda görünmez.
  expect((await request.delete(`${API}/models/xtts-v2/license-acceptance`)).status()).toBe(204);
  const revoked = (await (await request.get(`${API}/models/xtts-v2`)).json()).data;
  expect(revoked.license_acceptance).toBeUndefined();
});

test("kurulumlar listelenir; olmayan kurulum 404, geçersiz sürüm kurulamaz", async ({
  request,
}) => {
  const list = await request.get(`${API}/installations`);
  expect(list.status()).toBe(200);
  const items = (await list.json()).data as { status: string; runtime: string }[];
  expect(Array.isArray(items)).toBe(true);
  for (const i of items) expect(["transformers", "coqui-tts"]).toContain(i.runtime);
  expect(
    (await request.get(`${API}/installations/01a27700-0000-7000-8000-000000000000`)).status(),
  ).toBe(404);
  const missing = await request.post(`${API}/models/xtts-v2/versions/v9.9/install`);
  expect(missing.status()).toBe(404);
});
