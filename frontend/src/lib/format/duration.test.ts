import { describe, expect, it } from "vitest";

import { formatDuration } from "./duration";

describe("formatDuration", () => {
  it("en büyük iki birimi kullanır", () => {
    expect(formatDuration(45, "en")).toBe("45 sec");
    expect(formatDuration(7500, "en")).toBe("2 hr 5 min");
    expect(formatDuration(3 * 86400 + 4 * 3600 + 59, "en")).toBe("3 days 4 hr");
    expect(formatDuration(3600, "en")).toBe("1 hr");
    expect(formatDuration(0, "en")).toBe("0 sec");
  });
  it("Türkçe birimler", () => {
    expect(formatDuration(7500, "tr")).toMatch(/^2 sa\.? 5 dk\.?$/);
  });
});
