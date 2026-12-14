import { describe, expect, it } from "vitest";

import type { ModelDevices } from "@/test/models";

import {
  bestDeviceStatuses,
  bestLanguageSupport,
  catalogLanguages,
  deviceSummary,
  languageCodes,
  languageName,
} from "./summary";

const devices = (overrides: Partial<ModelDevices> = {}): ModelDevices => ({
  mps: "untested",
  mlx: "untested",
  cuda: "untested",
  cpu: "untested",
  ...overrides,
});

describe("bestLanguageSupport", () => {
  it("sürümler arasında en güçlü seviyeyi seçer", () => {
    const versions = [
      { languages: [{ code: "tr", support: "experimental" as const }] },
      { languages: [{ code: "tr", support: "community" as const }] },
    ];
    expect(bestLanguageSupport(versions, "tr")).toBe("community");
  });

  it("bölge alt etiketini aynı dil sayar, başka dili saymaz", () => {
    expect(
      bestLanguageSupport([{ languages: [{ code: "tr-tr", support: "official" }] }], "tr"),
    ).toBe("official");
    expect(bestLanguageSupport([{ languages: [{ code: "tk", support: "official" }] }], "tr")).toBe(
      undefined,
    );
  });

  it("sürüm yoksa destek yoktur", () => {
    expect(bestLanguageSupport([], "tr")).toBeUndefined();
  });
});

describe("cihaz özeti", () => {
  it("her cihaz için en güçlü durumu alır", () => {
    const statuses = bestDeviceStatuses([
      { devices: devices({ mps: "claimed", cuda: "unsupported" }) },
      { devices: devices({ mps: "verified", cuda: "untested" }) },
    ]);
    expect(statuses).toEqual({
      mps: "verified",
      mlx: "untested",
      cuda: "untested",
      cpu: "untested",
    });
  });

  it("test edilmemiş cihazları ne doğrulandı ne de destekleniyor sayar", () => {
    expect(deviceSummary({ versions: [{ ...versionStub, devices: devices() }] })).toEqual({
      verified: [],
      claimed: [],
    });
    expect(
      deviceSummary({
        versions: [{ ...versionStub, devices: devices({ cpu: "verified", mps: "claimed" }) }],
      }),
    ).toEqual({ verified: ["cpu"], claimed: ["mps"] });
  });

  it("sürümü olmayan modelde hiçbir cihaz doğrulanmış değildir", () => {
    expect(bestDeviceStatuses([])).toEqual(devices());
  });
});

const versionStub = {
  version: "v1",
  runtime: "x",
  languages: [
    { code: "en", support: "official" as const },
    { code: "tr", support: "official" as const },
  ],
  devices: devices(),
  capabilities: [],
  download_size_bytes: 1,
  trust_remote_code: false,
};

describe("diller", () => {
  it("dil kodlarını tekrarsız ve sırayla döndürür", () => {
    expect(
      languageCodes([
        versionStub,
        { ...versionStub, languages: [{ code: "de", support: "official" }] },
      ]),
    ).toEqual(["en", "tr", "de"]);
    expect(catalogLanguages([{ versions: [versionStub] }, { versions: [] }])).toEqual(["en", "tr"]);
  });

  it("dil adını arayüz dilinde verir, tanınmayan kodda kodu döndürür", () => {
    expect(languageName("tr", "tr")).toBe("Türkçe");
    expect(languageName("tr", "en")).toBe("Turkish");
    expect(languageName("zz", "tr")).toBe("zz");
  });
});
