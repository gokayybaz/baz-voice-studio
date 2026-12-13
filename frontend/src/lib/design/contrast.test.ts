import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { AA_NON_TEXT, AA_TEXT, contrastRatio } from "./contrast";

/** globals.css içindeki bir tema bloğunun (:root veya .dark) değişkenlerini okur. */
function readTheme(selector: ":root" | ".dark"): Record<string, string> {
  const css = readFileSync(join(process.cwd(), "src/app/globals.css"), "utf8");
  const escaped = selector.replace(".", "\\.");
  const block = new RegExp(`(?:^|\\n)${escaped} \\{([^}]*)\\}`).exec(css)?.[1];
  if (!block) throw new Error(`${selector} bloğu bulunamadı`);
  return Object.fromEntries(
    [...block.matchAll(/--([\w-]+):\s*(#[0-9a-f]{6});/gi)].map((m) => [m[1], m[2]]),
  );
}

const surfaces = ["background", "card", "popover", "muted", "sidebar"] as const;

describe("WCAG kontrastı", () => {
  it("hex biçimi dışında renk kullanılmaz (test her değeri ölçebilmeli)", () => {
    const css = readFileSync(join(process.cwd(), "src/app/globals.css"), "utf8");
    expect(css).not.toMatch(/oklch\(|rgb\(|hsl\(/);
  });

  describe.each([
    ["açık", ":root"],
    ["koyu", ".dark"],
  ] as const)("%s tema", (_name, selector) => {
    const t = readTheme(selector);
    const get = (key: string): string => {
      const value = t[key];
      if (!value) throw new Error(`--${key} tanımlı değil (${selector})`);
      return value;
    };

    it.each(surfaces)("metin renkleri %s zemininde AA (4.5:1) geçer", (surface) => {
      for (const text of [
        "foreground",
        "muted-foreground",
        "primary",
        "highlight",
        "success",
        "warning",
        "destructive",
      ]) {
        const ratio = contrastRatio(get(text), get(surface));
        expect(ratio, `--${text} / --${surface} = ${ratio.toFixed(2)}`).toBeGreaterThanOrEqual(
          AA_TEXT,
        );
      }
    });

    it("dolgulu renklerin üzerindeki metin AA geçer", () => {
      for (const fill of [
        "primary",
        "highlight",
        "success",
        "warning",
        "destructive",
        "sidebar-primary",
      ]) {
        const ratio = contrastRatio(get(`${fill}-foreground`), get(fill));
        expect(
          ratio,
          `--${fill}-foreground / --${fill} = ${ratio.toFixed(2)}`,
        ).toBeGreaterThanOrEqual(AA_TEXT);
      }
      for (const fill of ["secondary", "accent", "sidebar-accent"]) {
        const ratio = contrastRatio(get(`${fill}-foreground`), get(fill));
        expect(ratio, `--${fill}-foreground / --${fill}`).toBeGreaterThanOrEqual(AA_TEXT);
      }
    });

    it("form alanı sınırı ve odak halkası zeminden ayırt edilir (3:1)", () => {
      for (const surface of ["background", "card", "popover"]) {
        expect(
          contrastRatio(get("input"), get(surface)),
          `--input / --${surface}`,
        ).toBeGreaterThanOrEqual(AA_NON_TEXT);
        expect(
          contrastRatio(get("ring"), get(surface)),
          `--ring / --${surface}`,
        ).toBeGreaterThanOrEqual(AA_NON_TEXT);
      }
    });
  });
});

describe("contrastRatio", () => {
  it("bilinen değerleri doğru hesaplar", () => {
    expect(contrastRatio("#000000", "#ffffff")).toBeCloseTo(21, 5);
    expect(contrastRatio("#ffffff", "#ffffff")).toBeCloseTo(1, 5);
    expect(contrastRatio("#777777", "#ffffff")).toBeCloseTo(4.48, 2);
  });
  it("geçersiz rengi reddeder", () => {
    expect(() => contrastRatio("red", "#ffffff")).toThrow("Geçersiz renk");
  });
});
