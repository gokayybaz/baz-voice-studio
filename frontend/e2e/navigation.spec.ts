import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, test as base } from "@playwright/test";

import en from "../src/i18n/messages/en.json" with { type: "json" };
import tr from "../src/i18n/messages/tr.json" with { type: "json" };
import { navItems } from "../src/components/layout/nav";

/**
 * Her testte konsol hataları toplanır ve test sonunda boş olmaları beklenir
 * (ör. hidrasyon uyuşmazlığı). 404 testi beklenen ağ hatasını kendisi süzer.
 */
const test = base.extend<{ consoleErrors: string[] }>({
  consoleErrors: [
    async ({ page }, use) => {
      const errors: string[] = [];
      page.on("console", (msg) => {
        if (msg.type() === "error") errors.push(msg.text());
      });
      page.on("pageerror", (err) => errors.push(err.message));
      await use(errors);
      const unexpected = errors.filter((e) => !e.includes("404 (Not Found)"));
      expect(unexpected, unexpected.join("\n")).toEqual([]);
    },
    { auto: true },
  ],
});

async function expectNoA11yViolations(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
    .analyze();
  const summary = results.violations.map((v) => `${v.id}: ${v.nodes.length} öğe — ${v.help}`);
  expect(summary, summary.join("\n")).toEqual([]);
}

test.describe("gezinme (masaüstü)", () => {
  test("kenar çubuğundaki her sayfa açılır, doğru başlığı ve aktif öğeyi gösterir", async ({
    page,
  }) => {
    await page.goto("/");
    const sidebar = page.getByRole("navigation", { name: tr.nav.label });

    for (const { key, href } of navItems) {
      const title = tr.pages[key].title;
      await sidebar.getByRole("link", { name: title, exact: true }).click();
      await expect(page).toHaveURL(href === "/" ? "/" : href);
      await expect(page.getByRole("heading", { level: 1 })).toHaveText(
        key === "overview" ? tr.app.name : title,
      );
      await expect(sidebar.getByRole("link", { name: title, exact: true })).toHaveAttribute(
        "aria-current",
        "page",
      );
      await expect(page).toHaveTitle(new RegExp(`^${title} · BAZ Voice Studio$`));
    }
  });

  test("yer tutucu sayfa fazını açıkça belirtir", async ({ page }) => {
    await page.goto("/models/explore");
    await expect(page.getByTestId("phase-badge")).toHaveText("Geliştirme aşamasında · Phase 02");
    await expect(page.getByText("Bu sayfa Phase 02 kapsamında geliştirilecek")).toBeVisible();
  });

  test("detay sayfası üst öğeyi aktif gösterir", async ({ page }) => {
    await page.goto("/voices/ornek-id");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(tr.pages.voiceDetail.title);
    await expect(
      page
        .getByRole("navigation", { name: tr.nav.label })
        .getByRole("link", { name: tr.pages.voices.title }),
    ).toHaveAttribute("aria-current", "page");
  });

  test("bilinmeyen adres kabuk içinde 404 gösterir", async ({ page }) => {
    const response = await page.goto("/olmayan-sayfa");
    expect(response?.status()).toBe(404);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(tr.notFound.title);
    await expect(page.getByRole("navigation", { name: tr.nav.label })).toBeVisible();
  });

  test("dil İngilizceye geçer, adres önek alır ve sayfa korunur", async ({ page }) => {
    await page.goto("/tts");
    await page.getByRole("button", { name: /^Dil:/ }).click();
    await page.getByRole("menuitemradio", { name: "English" }).click();

    await expect(page).toHaveURL("/en/tts");
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(en.pages.tts.title);
    await expect(page.getByRole("navigation", { name: en.nav.label })).toBeVisible();

    await page.getByRole("button", { name: /^Language:/ }).click();
    await page.getByRole("menuitemradio", { name: "Türkçe" }).click();
    await expect(page).toHaveURL("/tts");
    await expect(page.locator("html")).toHaveAttribute("lang", "tr");
  });

  test("tarayıcı İngilizce olsa da varsayılan dil Türkçe", async ({ browser }) => {
    const context = await browser.newContext({ locale: "en-US" });
    const page = await context.newPage();
    await page.goto("/");
    await expect(page).toHaveURL("/");
    await expect(page.locator("html")).toHaveAttribute("lang", "tr");
    await context.close();
  });

  test("kenar çubuğu daralır ve tercih yeniden yüklemede korunur", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: tr.shell.collapseSidebar }).click();
    const expand = page.getByRole("button", { name: tr.shell.expandSidebar });
    await expect(expand).toBeVisible();
    // Daraltılmışken bağlantıların erişilebilir adı korunur.
    await expect(page.getByRole("link", { name: tr.pages.tts.title, exact: true })).toBeVisible();

    await page.reload();
    await expect(page.getByRole("button", { name: tr.shell.expandSidebar })).toBeVisible();
    await page.getByRole("button", { name: tr.shell.expandSidebar }).click();
    await expect(page.getByRole("button", { name: tr.shell.collapseSidebar })).toBeVisible();
  });

  test("tema açık/koyu arasında geçer", async ({ page }) => {
    await page.goto("/");
    await expect(page.locator("html")).toHaveClass(/\bdark\b/);
    await page.getByRole("button", { name: tr.shell.themeToLight }).click();
    await expect(page.locator("html")).toHaveClass(/\blight\b/);
    await page.getByRole("button", { name: tr.shell.themeToDark }).click();
    await expect(page.locator("html")).toHaveClass(/\bdark\b/);
  });

  test("kayıtlı açık temayla yeniden yükleme hidrasyon hatası vermez", async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem("theme", "light"));
    for (const path of ["/", "/voices/ornek-id", "/en/tts"]) {
      await page.goto(path);
      await expect(page.locator("html")).toHaveClass(/\blight\b/);
      await expect(
        page.getByRole("button", { name: /Koyu temaya geç|Switch to dark theme/ }),
      ).toBeVisible();
    }
  });

  test("klavye: ilk Tab 'İçeriğe geç' bağlantısına gider", async ({ page }) => {
    await page.goto("/settings");
    await page.keyboard.press("Tab");
    const skip = page.getByRole("link", { name: tr.shell.skipToContent });
    await expect(skip).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.locator("#main-content")).toBeFocused();
  });

  for (const theme of ["dark", "light"] as const) {
    test(`erişilebilirlik (axe, WCAG 2.2 AA) — ${theme} tema`, async ({ page }) => {
      await page.addInitScript((t) => localStorage.setItem("theme", t), theme);
      for (const path of ["/", "/models/explore", "/voices/ornek-id", "/en/settings"]) {
        await page.goto(path);
        await expect(page.locator("html")).toHaveClass(new RegExp(`\\b${theme}\\b`));
        await expectNoA11yViolations(page);
      }
    });
  }
});

test.describe("gezinme (mobil) @mobile", () => {
  test("kenar çubuğu çekmeceye dönüşür; seçim sonrası çekmece kapanır @mobile", async ({
    page,
  }) => {
    await page.goto("/");
    await expect(page.getByRole("navigation", { name: tr.nav.label })).toBeHidden();

    await page.getByRole("button", { name: tr.shell.openMenu }).click();
    const drawer = page.getByRole("dialog");
    await expect(drawer).toBeVisible();
    await drawer.getByRole("link", { name: tr.pages.stt.title, exact: true }).click();

    await expect(page).toHaveURL("/stt");
    await expect(drawer).toBeHidden();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(tr.pages.stt.title);
  });

  test("yatay taşma yok ve axe ihlali yok @mobile", async ({ page }) => {
    for (const path of ["/", "/audio/analysis"]) {
      await page.goto(path);
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(overflow, path).toBe(false);
      await expectNoA11yViolations(page);
    }
  });
});
