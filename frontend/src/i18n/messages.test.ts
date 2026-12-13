import { describe, expect, it } from "vitest";

import en from "./messages/en.json";
import tr from "./messages/tr.json";

type Tree = { [key: string]: string | Tree };

function flatten(tree: Tree, prefix = ""): Record<string, string> {
  return Object.fromEntries(
    Object.entries(tree).flatMap(([k, v]) =>
      typeof v === "string" ? [[`${prefix}${k}`, v]] : Object.entries(flatten(v, `${prefix}${k}.`)),
    ),
  );
}

/** ICU yer tutucuları: {version}, {phase, number, ::00} → version, phase */
const placeholders = (text: string) => [...text.matchAll(/\{(\w+)/g)].map((m) => m[1]).sort();

const trFlat = flatten(tr);
const enFlat = flatten(en);

describe("çeviri dosyaları", () => {
  it("tr ve en aynı anahtarlara sahip", () => {
    expect(Object.keys(enFlat).sort()).toEqual(Object.keys(trFlat).sort());
  });

  it("hiçbir çeviri boş değil", () => {
    for (const [key, value] of [...Object.entries(trFlat), ...Object.entries(enFlat)]) {
      expect(value.trim(), key).not.toBe("");
    }
  });

  it.each(Object.keys(trFlat))("%s: yer tutucular iki dilde aynı", (key) => {
    expect(placeholders(enFlat[key] ?? "")).toEqual(placeholders(trFlat[key] ?? ""));
  });
});
