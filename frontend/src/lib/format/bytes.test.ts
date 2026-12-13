import { describe, expect, it } from "vitest";

import { formatBytes, formatPercent } from "./bytes";

describe("formatBytes", () => {
  it.each([
    [0, "tr", true, "0 B"],
    [25769803776, "tr", true, "24,0 GB"],
    [25769803776, "en", true, "24.0 GB"],
    [494_384_795_648, "tr", false, "494 GB"],
    [1536, "en", true, "1.5 KB"],
  ] as const)("%d (%s, ikili=%s) → %s", (bytes, locale, binary, expected) => {
    expect(formatBytes(bytes, locale, { binary })).toBe(expected);
  });
});

describe("formatPercent", () => {
  it("yerel ondalık ayracı kullanır", () => {
    expect(formatPercent(78.04, "tr")).toBe("78,0");
    expect(formatPercent(78.04, "en")).toBe("78.0");
  });
});
