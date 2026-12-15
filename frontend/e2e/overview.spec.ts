import type { Page } from "@playwright/test";

import tr from "../src/i18n/messages/tr.json" with { type: "json" };
import { expect, expectNoA11yViolations, test } from "./fixtures";

const card = (page: Page, name: string) =>
  page.locator("[data-slot=card]", { has: page.getByRole("heading", { name }) });

test.describe("Genel Bakış", () => {
  test("durum, kaynaklar, etkinlik ve hızlı işlemler gerçek veriden gelir", async ({ page }) => {
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(tr.app.name);

    await expect(card(page, "Sistem").getByText("mps")).toBeVisible();
    await expect(card(page, "Kaynaklar").getByText("23,4")).toBeVisible();
    await expect(card(page, "Kaynaklar").getByText(tr.system.unmeasurable)).toBeVisible();

    const activity = card(page, tr.overview.activity.title);
    await expect(activity.getByText(tr.overview.activity.codes.api.started)).toBeVisible();
    await expect(activity.getByText(tr.overview.activity.codes.api.stopped)).toBeVisible();

    const actions = card(page, tr.overview.quickActions.title).getByRole("link");
    await expect(actions).toHaveCount(3);
    await actions.filter({ hasText: tr.pages.hardware.title }).click();
    await expect(page).toHaveURL("/system/hardware");
  });

  test("kütüphane kartları sayı göstermez", async ({ page }) => {
    await page.goto("/");
    const library = card(page, tr.overview.library.title);
    await expect(library.getByText("Phase 03 ile gelecek")).toBeVisible();
    await expect(library.getByText(/^\d+$/)).toHaveCount(0);
    await expectNoA11yViolations(page);
  });
});

test.describe("Genel Bakış — API kapalı", () => {
  test.use({ apiMode: "down" });

  test("API'ye ulaşılamadığını söyler, değer göstermez", async ({ page }) => {
    await page.goto("/");
    await expect(card(page, "Sistem").getByText(tr.system.status.apiUnreachable)).toBeVisible({
      timeout: 10_000,
    });
    await expect(card(page, "Kaynaklar").getByRole("progressbar")).toHaveCount(0);
    await expect(
      card(page, tr.overview.activity.title).getByText(tr.overview.activity.error),
    ).toBeVisible();
  });
});
