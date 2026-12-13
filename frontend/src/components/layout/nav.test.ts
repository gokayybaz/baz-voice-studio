import { existsSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import en from "@/i18n/messages/en.json";
import tr from "@/i18n/messages/tr.json";

import { findActiveItem, navItems, pages, isPageReady } from "./nav";

describe("findActiveItem", () => {
  it.each([
    ["/", "overview"],
    ["/projects", "projects"],
    ["/projects/abc", "projects"],
    ["/voices", "voices"],
    ["/voices/abc", "voices"],
    ["/voices/new", "voiceClone"],
    ["/audio/editor/123", "audioEditor"],
    ["/system/hardware/", "hardware"],
  ])("%s → %s", (path, key) => {
    expect(findActiveItem(path)?.key).toBe(key);
  });

  it("önek benzerliği yanlış eşleşme üretmez", () => {
    expect(findActiveItem("/voices-old")).toBeUndefined();
    expect(findActiveItem("/bilinmeyen")).toBeUndefined();
  });
});

describe("sayfa kaydı", () => {
  it("her menü öğesinin bir route dosyası var", () => {
    for (const { href } of navItems) {
      const file = join(process.cwd(), "src/app/[locale]/(studio)", href, "page.tsx");
      expect(existsSync(file), `${href} → ${file}`).toBe(true);
    }
  });

  it("her sayfanın iki dilde başlığı ve açıklaması var", () => {
    for (const key of Object.keys(pages) as (keyof typeof pages)[]) {
      expect(tr.pages[key].title, key).toBeTruthy();
      expect(en.pages[key].description, key).toBeTruthy();
    }
  });

  it("menü adresleri benzersiz", () => {
    const hrefs = navItems.map((i) => i.href);
    expect(new Set(hrefs).size).toBe(hrefs.length);
  });

  it("faz numaraları 1–7 arasında", () => {
    for (const [key, { phase }] of Object.entries(pages)) {
      expect(phase, key).toBeGreaterThanOrEqual(1);
      expect(phase, key).toBeLessThanOrEqual(7);
    }
  });
});

describe("isPageReady", () => {
  it("yalnızca fazı gelmiş ve bekleyen spike'ı olmayan sayfalar hazırdır", () => {
    expect(isPageReady("overview")).toBe(true);
    expect(isPageReady("hardware")).toBe(true);
    expect(isPageReady("voices")).toBe(false);
    expect(isPageReady("settings")).toBe(false);
  });
});
