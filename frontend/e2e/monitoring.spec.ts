import tr from "../src/i18n/messages/tr.json" with { type: "json" };
import { sampleResources } from "./api-mock";
import { expect, expectNoA11yViolations, test } from "./fixtures";

test.describe("Donanım İzleme", () => {
  test("ölçülen değerleri gösterir; GPU için değer uydurmaz", async ({ page }) => {
    await page.goto("/system/hardware");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(tr.pages.hardware.title);

    const cpu = page.locator("[data-slot=card]", {
      has: page.getByRole("heading", { name: "İşlemci" }),
    });
    await expect(cpu.getByText("23,4")).toBeVisible();
    await expect(cpu.getByText("Apple M4 Pro")).toBeVisible();

    const memory = page.locator("[data-slot=card]", {
      has: page.getByRole("heading", { name: "Bellek" }),
    });
    await expect(memory.getByText("16,8 GB / 24,0 GB")).toBeVisible();
    await expect(memory.getByText("Bellek baskısı: Normal")).toBeVisible();

    const gpu = page.locator("[data-slot=card]", {
      has: page.getByRole("heading", { name: "GPU" }),
    });
    await expect(gpu.getByText(tr.system.unmeasurable)).toBeVisible();
    await expect(gpu.getByText(/powermetrics/)).toBeVisible();
    await expect(gpu.getByRole("progressbar")).toHaveCount(0);

    const engine = page.locator("[data-slot=card]", {
      has: page.getByRole("heading", { name: "AI Engine" }),
    });
    await expect(engine.getByText("Bu makinede NVIDIA GPU yok.")).toBeVisible();

    await expect(page.getByText(/Son ölçüm: \d{2}:\d{2}:\d{2}/)).toBeVisible();
    await expectNoA11yViolations(page);
  });

  test("kenar çubuğu durumu sistem, cihaz ve belleği gösterir ve sayfaya götürür", async ({
    page,
  }) => {
    await page.goto("/");
    const status = page.getByRole("link", { name: /^Sistem durumu: Çalışıyor · MPS · RAM 70,0%$/ });
    await expect(status).toBeVisible();
    await status.click();
    await expect(page).toHaveURL("/system/hardware");
  });

  test("ölçüm SSE akışından gelir", async ({ page }) => {
    const sse = page.waitForRequest((r) => r.url().endsWith("/api/v1/events"));
    await page.goto("/system/hardware");
    await sse;
    expect(sampleResources.cpu.usage_percent).toBe(23.4);
  });
});

test.describe("Donanım İzleme — API kapalı", () => {
  test.use({ apiMode: "down" });

  test("hata ve tekrar dene gösterir; kenar çubuğu API'ye ulaşılamadığını söyler", async ({
    page,
  }) => {
    await page.goto("/system/hardware");
    const alert = page.getByRole("alert").filter({ hasText: tr.system.error.title });
    await expect(alert).toContainText(tr.system.error.title, { timeout: 10_000 });
    await expect(alert.getByRole("button", { name: "Tekrar dene" })).toBeVisible();
    await expect(
      page.getByRole("link", { name: /^Sistem durumu: API'ye ulaşılamıyor$/ }),
    ).toBeVisible();
    await expect(page.getByText(/RAM/)).toHaveCount(0);
  });
});
