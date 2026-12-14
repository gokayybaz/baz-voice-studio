import { describe, expect, it } from "vitest";

import {
  filtersFromParams,
  hasActiveFilters,
  includesUntested,
  paramsFromFilters,
} from "./filters";

const parse = (query: string) => filtersFromParams(new URLSearchParams(query));

describe("filtersFromParams", () => {
  it("geçerli parametreleri API filtresine çevirir", () => {
    expect(
      parse(
        "task=tts&language=TR&language_support=official,community&device=mps&device_status=verified,claimed,untested&commercial_use=allowed&q=%20xtts%20",
      ),
    ).toEqual({
      task: "tts",
      language: "tr",
      language_support: ["official", "community"],
      device: "mps",
      device_status: ["verified", "claimed", "untested"],
      commercial_use: "allowed",
      q: "xtts",
    });
  });

  it("boş adreste filtre üretmez", () => {
    expect(parse("")).toEqual({});
  });

  it.each([
    ["task=music", {}],
    ["language=türkçe", {}],
    ["commercial_use=maybe", {}],
    ["device=tpu&device_status=verified", {}],
    ["q=%20%20", {}],
  ])("geçersiz değeri atar: %s", (query, expected) => {
    expect(parse(query)).toEqual(expected);
  });

  it("bağımlı parametreyi ana parametre olmadan atar (API 400 verirdi)", () => {
    expect(parse("language_support=official")).toEqual({});
    expect(parse("device_status=untested")).toEqual({});
  });

  it("listede tek bir geçersiz değer varsa listeyi bütünüyle atar", () => {
    expect(parse("device=cuda&device_status=verified,maybe")).toEqual({ device: "cuda" });
  });

  it("tekrarlanan liste değerlerini teke indirir", () => {
    expect(parse("language=tr&language_support=official,official")).toEqual({
      language: "tr",
      language_support: ["official"],
    });
  });

  it("aramayı 100 karakterle sınırlar (çok baytlı karakterler dahil)", () => {
    expect(parse(`q=${"ş".repeat(150)}`).q).toBe("ş".repeat(100));
  });
});

describe("paramsFromFilters", () => {
  it("listeleri virgülle birleştirir, boş değerleri yazmaz, ek parametreyi korur", () => {
    const params = paramsFromFilters(
      { device: "mps", device_status: ["verified", "claimed", "untested"], q: "" },
      { model: "xtts-v2", empty: undefined },
    );
    expect(params.toString()).toBe(
      "device=mps&device_status=verified%2Cclaimed%2Cuntested&model=xtts-v2",
    );
  });

  it("ayrıştırma ile gidiş-dönüş kayıpsızdır", () => {
    const filters = parse(
      "q=whisper&task=stt&language=tr&language_support=official&commercial_use=unknown",
    );
    expect(filtersFromParams(paramsFromFilters(filters))).toEqual(filters);
  });
});

describe("yardımcılar", () => {
  it("etkin filtre olup olmadığını söyler", () => {
    expect(hasActiveFilters({})).toBe(false);
    expect(hasActiveFilters({ task: "tts" })).toBe(true);
  });

  it("test edilmemişler varsayılan olarak dahil değildir", () => {
    expect(includesUntested({ device: "mps" })).toBe(false);
    expect(includesUntested({ device: "mps", device_status: ["untested"] })).toBe(true);
  });
});
