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
