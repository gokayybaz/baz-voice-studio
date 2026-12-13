import { describe, expect, it, vi } from "vitest";

vi.mock("@/i18n/navigation", () => ({ usePathname: () => "/" }));

const { localizedPath } = await import("./locale-switcher");

describe("localizedPath", () => {
  it.each([
    ["/", "tr", "/"],
    ["/", "en", "/en"],
    ["/tts", "tr", "/tts"],
    ["/tts", "en", "/en/tts"],
    ["/voices/abc", "en", "/en/voices/abc"],
  ] as const)("%s (%s) → %s", (path, locale, expected) => {
    expect(localizedPath(path, locale)).toBe(expected);
  });
});
