import AxeBuilder from "@axe-core/playwright";
import { expect, type Page, test as base } from "@playwright/test";

import { mockApi } from "./api-mock";

type Fixtures = {
  /** API taklidi: ok (varsayılan), down, ya da live (taklit yok; smoke testi). */
  apiMode: "ok" | "down" | "live";
  consoleErrors: string[];
};

/**
 * - API her testte taklit edilir (backend gerekmez).
 * - Konsol hataları test sonunda boş olmalıdır (ör. hidrasyon uyuşmazlığı).
 *   404 testi ve `down` modu beklenen ağ hatalarını süzer.
 */
export const test = base.extend<Fixtures>({
  apiMode: ["ok", { option: true }],
  consoleErrors: [
    async ({ page, apiMode }, use) => {
      if (apiMode !== "live") await mockApi(page, apiMode);
      const errors: string[] = [];
      page.on("console", (msg) => {
        if (msg.type() === "error") errors.push(`${msg.text()} @ ${page.url()}`);
      });
      page.on("pageerror", (err) => errors.push(`${err.message} @ ${page.url()}`));
      await use(errors);
      const expected = (e: string) =>
        e.includes("404 (Not Found)") ||
        (apiMode === "down" && /ERR_CONNECTION_REFUSED|EventSource/.test(e));
      const unexpected = errors.filter((e) => !expected(e));
      expect(unexpected, unexpected.join("\n")).toEqual([]);
    },
    { auto: true },
  ],
});

export { expect };

export async function expectNoA11yViolations(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa", "wcag22aa"])
    .analyze();
  const summary = results.violations.map((v) => `${v.id}: ${v.nodes.length} öğe — ${v.help}`);
  expect(summary, summary.join("\n")).toEqual([]);
}
