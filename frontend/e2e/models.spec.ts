import type { Page } from "@playwright/test";

import tr from "../src/i18n/messages/tr.json" with { type: "json" };
import { expect, expectNoA11yViolations, test } from "./fixtures";

const card = (page: Page, key: string) => page.locator(`[data-model="${key}"]`);

test.describe("Model Kaşifi", () => {
  test("katalogu lisans, Türkçe desteği ve test durumuyla listeler", async ({ page }) => {
    await page.goto("/models/explore");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(tr.pages.modelsExplore.title);
    await expect(page.getByRole("status")).toHaveText("2 model");

    const xtts = card(page, "xtts-v2");
    await expect(xtts.getByText(tr.models.commercial.not_allowed)).toBeVisible();
    await expect(xtts.getByText("Türkçe · Resmi")).toBeVisible();
    await expect(xtts.getByText(tr.models.card.untested)).toBeVisible();
    await expect(
      card(page, "whisper-large-v3-turbo").getByText(tr.models.commercial.allowed),
    ).toBeVisible();
  });

  test("filtreler adrese yazılır; cihaz filtresi test edilmemiş modeli uyumlu göstermez", async ({
    page,
  }) => {
    await page.goto("/models/explore");
    await page.getByLabel(tr.models.filters.task).selectOption("stt");
    await expect(page).toHaveURL("/models/explore?task=stt");
    await expect(page.locator("[data-model]")).toHaveCount(1);

    await page.reload();
    await expect(page.getByLabel(tr.models.filters.task)).toHaveValue("stt");
    await page.getByRole("button", { name: tr.models.filters.clear }).first().click();
    await expect(page.locator("[data-model]")).toHaveCount(2);

    await page.getByLabel(tr.models.filters.device).selectOption("mps");
    await expect(page.getByText(tr.models.empty.deviceTitle)).toBeVisible();
    await page.getByRole("button", { name: tr.models.empty.showUntested }).click();
    await expect(page.locator("[data-model]")).toHaveCount(2);
    await expect(page).toHaveURL(/device_status=verified%2Cclaimed%2Cuntested/);
  });

  test("kart seçilince sağ panelde ayrıntı açılır; bağlantı paylaşılabilir", async ({ page }) => {
    await page.goto("/models/explore");
    await card(page, "xtts-v2").getByRole("button", { name: "XTTS-v2" }).click();
    await expect(page).toHaveURL("/models/explore?model=xtts-v2");

    const panel = page.getByRole("complementary", { name: tr.shell.inspector });
    await expect(panel.getByRole("heading", { name: "XTTS-v2" })).toBeVisible();
    await expect(panel.getByText("Coqui Public Model License 1.0.0")).toBeVisible();
    await expect(panel.locator("[data-device=mps]")).toContainText(tr.models.deviceStatus.untested);

    await page.goto("/models/explore?model=whisper-large-v3-turbo");
    await expect(panel.getByRole("heading", { name: "Whisper large-v3-turbo" })).toBeVisible();
  });

  test("lisans onaylanır, indirme başlar, duraklatılır ve onayla iptal edilir", async ({
    page,
  }) => {
    await page.goto("/models/explore?model=xtts-v2");
    const panel = page.getByRole("complementary", { name: tr.shell.inspector });
    await panel.getByRole("button", { name: /^İndir \(/ }).click();

    // Lisans penceresi: ticari kullanıma kapalı uyarısı, kutu işaretlenmeden onay yok.
    const license = page.getByRole("dialog", { name: "XTTS-v2 lisansı" });
    await expect(license.getByRole("note")).toContainText("ticari kullanıma izin vermiyor");
    const confirm = license.getByRole("button", { name: tr.models.license.acceptAndDownload });
    await expect(confirm).toBeDisabled();
    await license.evaluate((el) =>
      Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished)),
    );
    await expectNoA11yViolations(page);
    await license.getByLabel(tr.models.license.agree).check();
    await confirm.click();

    await expect(panel.getByText(tr.models.download.status.downloading)).toBeVisible();
    await expect(panel.getByText(/^Kabul edildi · /)).toBeVisible();
    await expect(
      panel.getByRole("progressbar", { name: tr.models.download.progressLabel }),
    ).toHaveAttribute("aria-valuenow", "25");
    await panel.getByRole("button", { name: tr.models.download.pause }).click();
    await expect(panel.getByText(tr.models.download.status.paused)).toBeVisible();
    // Yenileme sonrası durum API'den gelir.
    await page.reload();
    await expect(panel.getByText(tr.models.download.status.paused)).toBeVisible();

    await panel.getByRole("button", { name: tr.models.download.cancel }).click();
    const dialog = page.getByRole("dialog", { name: tr.models.download.cancelTitle });
    await expect(dialog).toBeVisible();
    // Açılış animasyonu bitmeden axe yarı saydam renkleri ölçer.
    await dialog.evaluate((el) =>
      Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished)),
    );
    await expectNoA11yViolations(page);
    await dialog.getByRole("button", { name: tr.models.download.cancelConfirm }).click();
    await expect(panel.getByRole("button", { name: /^İndir \(/ })).toBeVisible();
  });

  test("doğrulanmış indirme kurulur, Kurulu Modeller'de görünür ve onayla kaldırılır", async ({
    page,
  }) => {
    await page.goto("/models/explore?model=whisper-large-v3-turbo");
    const panel = page.getByRole("complementary", { name: tr.shell.inspector });
    await expect(
      panel.getByText(tr.models.download.status.completed, { exact: true }),
    ).toBeVisible();
    await panel.getByRole("button", { name: tr.models.install.start }).click();
    await expect(panel.getByText(tr.models.install.status.pending, { exact: true })).toBeVisible();
    await expect(
      panel.getByRole("list", { name: tr.models.install.stepsLabel }).getByRole("listitem"),
    ).toHaveCount(3);
    await expectNoA11yViolations(page);

    // API'de kurulum bitti: Kurulu Modeller sayfası ortam özetini gösterir.
    await page.getByRole("link", { name: tr.pages.modelsInstalled.title }).first().click();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(
      tr.pages.modelsInstalled.title,
    );
    const item = page.locator('[data-installation="installed"]');
    await expect(item.getByText(tr.models.install.status.installed, { exact: true })).toBeVisible();
    await expect(item.getByText("MPS: var · CUDA: yok")).toBeVisible();
    await expectNoA11yViolations(page);

    await item.getByRole("link", { name: tr.models.installed.open }).click();
    await expect(panel.getByText(tr.models.install.help.installed)).toBeVisible();
    await expect(panel.getByRole("list", { name: tr.models.install.smokeLabel })).toBeVisible();
    // Kurulu sürümde indirme bloğu yok.
    await expect(panel.getByRole("heading", { name: tr.models.download.title })).toHaveCount(0);

    await panel.getByRole("button", { name: tr.models.install.remove }).click();
    const dialog = page.getByRole("dialog", { name: tr.models.install.removeTitle });
    await dialog.getByRole("button", { name: tr.models.install.removeConfirm }).click();
    await expect(panel.getByRole("heading", { name: tr.models.install.title })).toHaveCount(0);

    await page.goto("/models/installed");
    await expect(page.getByText(tr.models.installed.empty)).toBeVisible();
  });

  test("Hugging Face ile karşılaştırma sonucu panelde görünür", async ({ page }) => {
    await page.goto("/models/explore?model=xtts-v2");
    const panel = page.getByRole("complementary", { name: tr.shell.inspector });
    await expect(panel.getByText(tr.models.hub.status.unchecked)).toBeVisible();
    await panel.getByRole("button", { name: tr.models.hub.check }).click();
    await expect(panel.getByText(tr.models.hub.status.verified)).toBeVisible();
    await expect(panel.getByText(tr.models.hub.gated.none)).toBeVisible();
    await expectNoA11yViolations(page);
  });

  for (const theme of ["dark", "light"] as const) {
    test(`erişilebilirlik: liste ve açık panel — ${theme} tema`, async ({ page }) => {
      await page.addInitScript((t) => localStorage.setItem("theme", t), theme);
      await page.goto("/models/explore?model=xtts-v2&device=mps");
      await expect(page.getByText(tr.models.empty.deviceTitle)).toBeVisible();
      await expect(page.getByRole("heading", { name: "XTTS-v2" })).toBeVisible();
      await expectNoA11yViolations(page);
    });
  }
});

test.describe("Model Kaşifi (mobil) @mobile", () => {
  test("yatay taşma yok, ayrıntı çekmecede açılır, axe ihlali yok @mobile", async ({ page }) => {
    await page.goto("/models/explore");
    await expect(page.locator("[data-model]")).toHaveCount(2);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow).toBe(false);
    await expectNoA11yViolations(page);

    await card(page, "xtts-v2").getByRole("button", { name: "XTTS-v2" }).click();
    const drawer = page.getByRole("dialog");
    await expect(drawer.getByRole("heading", { name: "XTTS-v2" })).toBeVisible();
    await expectNoA11yViolations(page);
  });
});

test.describe("Model Kaşifi — API kapalı", () => {
  test.use({ apiMode: "down" });

  test("hata ve tekrar dene gösterir, model uydurmaz", async ({ page }) => {
    await page.goto("/models/explore");
    const alert = page.getByRole("alert").filter({ hasText: tr.models.error.title });
    await expect(alert).toBeVisible({ timeout: 10_000 });
    await expect(alert.getByRole("button", { name: "Tekrar dene" })).toBeVisible();
    await expect(page.locator("[data-model]")).toHaveCount(0);
  });
});
