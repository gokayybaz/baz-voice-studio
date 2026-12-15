import type { components } from "@/lib/api/schema.gen";

/**
 * Model kataloğu örnekleri: birim ve uçtan uca testler ortak kullanır.
 * İlk ikisi repodaki katalogdan (registry/catalog) kısaltılmıştır; üçüncüsü
 * kurgusaldır ve kartın diğer durumlarını (doğrulanmış cihaz, uzak kod,
 * Türkçe yok, belirsiz lisans) sınamak için vardır.
 */
type Schemas = components["schemas"];
export type ModelDevices = Schemas["ModelDevices"];

const untested: ModelDevices = {
  mps: "untested",
  mlx: "untested",
  cuda: "untested",
  cpu: "untested",
};

export const whisperDetail: Schemas["ModelDetail"] = {
  key: "whisper-large-v3-turbo",
  name: "Whisper large-v3-turbo",
  provider: "OpenAI",
  task: "stt",
  description: {
    tr: "Whisper large-v3'ün budanmış ve ince ayarlı sürümü. Çok dilli konuşma tanıma.",
    en: "A pruned and fine-tuned version of Whisper large-v3. Multilingual speech recognition.",
  },
  homepage: "https://huggingface.co/openai/whisper-large-v3-turbo",
  license: {
    id: "MIT",
    name: "MIT License",
    url: "https://opensource.org/license/mit",
    commercial_use: "allowed",
    source: {
      url: "https://huggingface.co/openai/whisper-large-v3-turbo",
      checked_at: "2026-12-14",
    },
  },
  catalog_status: "active",
  catalog_file: "whisper-large-v3-turbo.yaml",
  synced_at: "2026-12-14T06:30:45Z",
  versions: [
    {
      version: "v3-turbo",
      catalog_status: "active",
      source: {
        type: "huggingface",
        repository: "openai/whisper-large-v3-turbo",
        revision: "41f01f3fe87f28c78e2fbf8b568835947dd65ed9",
      },
      runtime: "transformers",
      languages: [
        { code: "en", support: "official" },
        { code: "tr", support: "official" },
        { code: "de", support: "official" },
      ],
      languages_source: {
        url: "https://huggingface.co/openai/whisper-large-v3-turbo",
        checked_at: "2026-12-14",
      },
      devices: untested,
      capabilities: ["multilingual", "timestamps", "translation"],
      files: [
        { path: "config.json", size_bytes: 1256 },
        {
          path: "model.safetensors",
          size_bytes: 1617824864,
          sha256: "542566a422ae4f3fd23f1ba11add198fca01bbf82e66e6a2857b3f608b1eb9d1",
        },
      ],
      download_size_bytes: 1622443339,
      trust_remote_code: false,
      hub: {
        status: "verified",
        stale: false,
        checked_at: "2026-12-15T09:00:00Z",
        last_attempt_at: "2026-12-15T09:00:00Z",
        issues: [],
        gated: "none",
        downloads: 4_100_000,
        likes: 2500,
        last_modified: "2024-10-04T15:31:03Z",
        pipeline_tag: "automatic-speech-recognition",
        library_name: "transformers",
        license: "mit",
        license_matches: true,
      },
    },
  ],
};

export const xttsDetail: Schemas["ModelDetail"] = {
  key: "xtts-v2",
  name: "XTTS-v2",
  provider: "Coqui",
  task: "tts",
  description: {
    tr: "Yaklaşık 6 saniyelik bir referans kayıtla ses klonlayabilen, 17 dilde konuşma üreten model.",
    en: "Generates speech in 17 languages and clones a voice from a ~6-second reference clip.",
  },
  homepage: "https://huggingface.co/coqui/XTTS-v2",
  license: {
    id: "LicenseRef-CPML",
    name: "Coqui Public Model License 1.0.0",
    url: "https://coqui.ai/cpml",
    commercial_use: "not_allowed",
    source: {
      url: "https://huggingface.co/coqui/XTTS-v2/blob/6c2b0d75eae4b7047358e3b6bd9325f857d43f77/LICENSE.txt",
      checked_at: "2026-12-14",
    },
  },
  catalog_status: "active",
  catalog_file: "xtts-v2.yaml",
  synced_at: "2026-12-14T06:30:45Z",
  versions: [
    {
      version: "v2.0",
      catalog_status: "active",
      source: {
        type: "huggingface",
        repository: "coqui/XTTS-v2",
        revision: "6c2b0d75eae4b7047358e3b6bd9325f857d43f77",
      },
      runtime: "coqui-tts",
      languages: [
        { code: "en", support: "official" },
        { code: "tr", support: "official" },
        { code: "zh-cn", support: "official" },
      ],
      languages_source: {
        url: "https://huggingface.co/coqui/XTTS-v2/blob/6c2b0d75eae4b7047358e3b6bd9325f857d43f77/README.md",
        checked_at: "2026-12-14",
      },
      devices: untested,
      capabilities: ["voice_cloning", "multilingual", "cross_lingual"],
      files: [
        { path: "config.json", size_bytes: 4368 },
        {
          path: "model.pth",
          size_bytes: 1867929118,
          sha256: "c7ea20001c6a0a841c77e252d8409f6a74fb423e79b3206a0771ba5989776187",
        },
      ],
      download_size_bytes: 2087000000,
      trust_remote_code: false,
    },
  ],
};

/** Kurgusal: kaldırılmış eski sürüm, doğrulanmış cihaz, uzak kod, Türkçe yok. */
export const fictionalDetail: Schemas["ModelDetail"] = {
  key: "ornek-ayirici",
  name: "Örnek Ayırıcı",
  provider: "Örnek Lab",
  task: "separation",
  description: { tr: "Test için kurgusal model.", en: "Fictional model for tests." },
  license: {
    id: "LicenseRef-Ornek",
    name: "Örnek Lisans",
    url: "https://example.com/license",
    commercial_use: "unknown",
    source: { url: "https://example.com/license", checked_at: "2026-12-01" },
  },
  catalog_status: "active",
  catalog_file: "ornek-ayirici.yaml",
  synced_at: "2026-12-14T06:30:45Z",
  versions: [
    {
      version: "v1",
      catalog_status: "removed",
      source: { type: "huggingface", repository: "ornek/ayirici", revision: "a".repeat(40) },
      runtime: "torch",
      languages: [],
      devices: untested,
      capabilities: [],
      files: [{ path: "model.bin", size_bytes: 1000 }],
      download_size_bytes: 1000,
      trust_remote_code: false,
    },
    {
      version: "v2",
      catalog_status: "active",
      source: { type: "huggingface", repository: "ornek/ayirici", revision: "b".repeat(40) },
      runtime: "torch",
      languages: [{ code: "en", support: "community" }],
      devices: { mps: "verified", mlx: "unsupported", cuda: "claimed", cpu: "untested" },
      capabilities: ["stems"],
      files: [{ path: "model.bin", size_bytes: 350_000_000 }],
      download_size_bytes: 350_000_000,
      parameter_count: 120_000_000,
      trust_remote_code: true,
      hub: {
        status: "mismatch",
        stale: false,
        checked_at: "2026-12-15T09:00:00Z",
        last_attempt_at: "2026-12-15T10:00:00Z",
        last_error: "hub HTTP 429: Too many requests",
        issues: [
          {
            path: "model.bin",
            kind: "size_mismatch",
            catalog_size: 350_000_000,
            hub_size: 351_000_000,
          },
        ],
        gated: "manual",
        license: "apache-2.0",
        license_matches: false,
      },
    },
  ],
};

/** Ayrıntıdan liste özeti: yalnızca etkin sürümler, sözleşmedeki alanlar. */
export function toSummary(detail: Schemas["ModelDetail"]): Schemas["ModelSummary"] {
  return {
    key: detail.key,
    name: detail.name,
    provider: detail.provider,
    task: detail.task,
    description: detail.description,
    license: detail.license,
    versions: detail.versions
      .filter((v) => v.catalog_status === "active")
      .map((v) => ({
        version: v.version,
        runtime: v.runtime,
        languages: v.languages,
        devices: v.devices,
        capabilities: v.capabilities,
        download_size_bytes: v.download_size_bytes,
        trust_remote_code: v.trust_remote_code,
        ...(v.parameter_count ? { parameter_count: v.parameter_count } : {}),
        // hub yalnızca ayrıntıda (ModelVersionDetail) yer alır.
      })),
  };
}

/** Repodaki katalog (ada göre sıralı, API'nin döndürdüğü gibi). */
export const catalogDetails = [whisperDetail, xttsDetail];
export const catalogSummaries = catalogDetails.map(toSummary);

/**
 * Whisper sürümünün indirmesi; varsayılan: çeyreği inmiş, 8 MB/sn. Tamamlanan
 * doğrulanmıştır (`verified_at`); doğrulanmamış için `verified_at: undefined`.
 */
export function downloadOf(
  status: Schemas["DownloadStatus"],
  overrides: Partial<Schemas["ModelDownload"]> = {},
): Schemas["ModelDownload"] {
  return {
    id: "01a276eb-6875-72ce-b3ce-2979a4f92685",
    model_key: "whisper-large-v3-turbo",
    model_name: "Whisper large-v3-turbo",
    version: "v3-turbo",
    status,
    source_revision: "41f01f3fe87f28c78e2fbf8b568835947dd65ed9",
    files_total: 11,
    files_hashed: 1,
    bytes_total: 1622443339,
    bytes_done: status === "completed" || status === "verifying" ? 1622443339 : 405_610_834,
    bytes_to_verify: 1617824864,
    bytes_verified: status === "completed" ? 1617824864 : 0,
    ...(status === "downloading"
      ? { speed_bps: 8_000_000, current_file: "model.safetensors" }
      : {}),
    ...(status === "completed"
      ? { finished_at: "2026-12-15T10:05:00Z", verified_at: "2026-12-15T10:05:00Z" }
      : {}),
    created_at: "2026-12-15T10:00:00Z",
    updated_at: "2026-12-15T10:00:00Z",
    started_at: "2026-12-15T10:00:00Z",
    ...overrides,
  };
}

/** Lisansı kabul edilmiş model ayrıntısı. */
export function withLicenseAccepted(detail: Schemas["ModelDetail"]): Schemas["ModelDetail"] {
  return {
    ...detail,
    license_acceptance: {
      license_id: detail.license.id,
      license_name: detail.license.name,
      license_url: detail.license.url,
      accepted_at: "2026-12-15T09:00:00Z",
    },
  };
}

/** Whisper sürümünün kurulumu; durumuna göre alanlar dolu gelir. */
export function installationOf(
  status: Schemas["InstallationStatus"],
  overrides: Partial<Schemas["ModelInstallation"]> = {},
): Schemas["ModelInstallation"] {
  const done = status === "installed" || status === "failed";
  return {
    id: "01a27700-0000-7000-8000-0000000000e1",
    model_key: "whisper-large-v3-turbo",
    model_name: "Whisper large-v3-turbo",
    version: "v3-turbo",
    status,
    runtime: "transformers",
    source_revision: "41f01f3fe87f28c78e2fbf8b568835947dd65ed9",
    ...(status === "installing" ? { phase: "smoke" as const } : {}),
    ...(done
      ? {
          python_version: "3.12.13",
          packages: [
            { name: "torch", version: "2.15.0" },
            { name: "transformers", version: "5.27.1" },
            { name: "numpy", version: "2.4.0" },
          ],
          smoke_test: {
            ok: status === "installed",
            python: "3.12.13",
            packages: { torch: "2.15.0", transformers: "5.27.1" },
            devices: { cuda: false, mps: true },
            checks: [
              { name: "imports", ok: true, detail: "torch 2.15.0" },
              status === "installed"
                ? { name: "config", ok: true, detail: "model_type=whisper" }
                : { name: "config", ok: false, detail: "OSError: config.json okunamadı" },
            ],
          },
        }
      : {}),
    ...(status === "failed" ? { error: "duman testi geçmedi: config: OSError" } : {}),
    ...(status === "installed" ? { installed_at: "2026-12-15T10:10:00Z" } : {}),
    created_at: "2026-12-15T10:06:00Z",
    updated_at: "2026-12-15T10:06:00Z",
    started_at: "2026-12-15T10:06:01Z",
    ...overrides,
  };
}
