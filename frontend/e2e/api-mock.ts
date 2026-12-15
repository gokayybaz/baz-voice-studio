import type { Page } from "@playwright/test";

import type { components } from "../src/lib/api/schema.gen";
import { catalogDetails, catalogSummaries } from "../src/test/models";

/**
 * Uçtan uca testlerde backend çalışmaz: API yanıtları sözleşme tipleriyle
 * (schema.gen.ts) yazılmış örneklerle taklit edilir. Tipler sözleşmeden
 * üretildiği için örnek sözleşmeden saparsa typecheck kırılır.
 */
type Schemas = components["schemas"];

export const API = "http://127.0.0.1:8410/api/v1";

export const sampleHealth: Schemas["Health"] = {
  status: "ok",
  service: "baz-api",
  version: "0.1.0",
  commit: "e2e",
  started_at: "2026-12-13T10:00:00Z",
  uptime_seconds: 3725,
  checks: [
    { name: "postgres", status: "ok", critical: true, latency_ms: 1.4 },
    { name: "redis", status: "ok", critical: false, latency_ms: 0.6 },
    { name: "engine", status: "ok", critical: false, latency_ms: 8.2 },
  ],
};

export const sampleResources: Schemas["Resources"] = {
  measured_at: "2026-12-13T12:00:00Z",
  sample_interval_ms: 2000,
  cpu: {
    usage_percent: 23.4,
    logical_cores: 14,
    physical_cores: 14,
    model: "Apple M4 Pro",
    load_average: { one: 3.1, five: 2.7, fifteen: 2.2 },
  },
  memory: {
    total_bytes: 25769803776,
    used_bytes: 18039862886,
    available_bytes: 7729940890,
    used_percent: 70,
    swap_total_bytes: 3221225472,
    swap_used_bytes: 1073741824,
    pressure: "normal",
  },
  disk: {
    path: "/veri",
    total_bytes: 494_384_795_648,
    free_bytes: 109_000_000_000,
    used_percent: 77.9,
  },
  gpu: { usage_percent: null },
  unavailable: [
    {
      metric: "gpu.usage_percent",
      reason:
        "macOS'ta GPU kullanımı yalnızca yönetici yetkisiyle (powermetrics) okunabilir; BAZ bu yetkiyi istemez.",
    },
  ],
};

export const sampleEngine: Schemas["EngineStatus"] = {
  status: "ok",
  version: "0.1.0",
  preferred_device: "mps",
  backends: [
    { name: "mps", available: true, reason: null },
    { name: "mlx", available: true, reason: null },
    { name: "cuda", available: false, reason: "Bu makinede NVIDIA GPU yok." },
    { name: "cpu", available: true, reason: null },
  ],
  hardware: {
    os: "Darwin",
    os_version: "27.2",
    machine: "arm64",
    cpu_model: "Apple M4 Pro",
    total_memory_bytes: 25769803776,
    unified_memory: true,
    gpu_names: ["Apple M4 Pro"],
  },
};

export const sampleActivity: Schemas["ActivityEvent"][] = [
  {
    id: "01a27121-0000-7000-8000-000000000002",
    level: "INFO",
    source: "api",
    code: "api.started",
    message: "API başlatıldı.",
    created_at: "2026-12-13T11:59:00Z",
  },
  {
    id: "01a27121-0000-7000-8000-000000000001",
    level: "INFO",
    source: "api",
    code: "api.stopped",
    message: "API kapatıldı.",
    created_at: "2026-12-13T11:58:00Z",
  },
];

const cors = { "Access-Control-Allow-Origin": "*" };
const json = (data: unknown) => ({
  status: 200,
  headers: { ...cors, "Content-Type": "application/json" },
  body: JSON.stringify({ data, meta: { request_id: "e2e" } }),
});

/** API'yi örnek yanıtlarla taklit eder; `down` modunda bağlantı reddedilir. */
export async function mockApi(page: Page, mode: "ok" | "down" = "ok") {
  // İndirmeler ve lisans kabulleri sayfa başına tutulur:
  // lisans kabulü → başlat → iniyor (%25) → duraklat/devam/iptal/sil.
  const downloads = new Map<string, Schemas["ModelDownload"]>();
  const acceptances = new Map<string, Schemas["LicenseAcceptance"]>();
  // Kurulum: Whisper'ın doğrulanmış bir indirmesi hazır; kur → sırada (yanıt),
  // API'de hemen kurulu olur (ortam ve duman testi gerçek API testlerinde).
  const installations = new Map<string, Schemas["ModelInstallation"]>();
  const whisper = catalogDetails.find((m) => m.key === "whisper-large-v3-turbo")!;
  const whisperVersion = whisper.versions[0]!;
  acceptances.set(whisper.key, {
    license_id: whisper.license.id,
    license_name: whisper.license.name,
    license_url: whisper.license.url,
    accepted_at: "2026-12-15T09:00:00Z",
  });
  downloads.set(`${whisper.key}/${whisperVersion.version}`, {
    id: "01a276eb-0000-7000-8000-0000000000aa",
    model_key: whisper.key,
    model_name: whisper.name,
    version: whisperVersion.version,
    status: "completed",
    source_revision: whisperVersion.source.revision,
    files_total: whisperVersion.files.length,
    files_hashed: whisperVersion.files.filter((f) => f.sha256).length,
    bytes_total: whisperVersion.download_size_bytes,
    bytes_done: whisperVersion.download_size_bytes,
    bytes_to_verify: 1,
    bytes_verified: 1,
    created_at: "2026-12-15T09:00:00Z",
    updated_at: "2026-12-15T09:05:00Z",
    started_at: "2026-12-15T09:00:00Z",
    finished_at: "2026-12-15T09:05:00Z",
    verified_at: "2026-12-15T09:05:00Z",
  });
  const withDownloads = (model: Schemas["ModelDetail"]): Schemas["ModelDetail"] => ({
    ...model,
    ...(acceptances.has(model.key) ? { license_acceptance: acceptances.get(model.key) } : {}),
    versions: model.versions.map((v) => {
      const slot = `${model.key}/${v.version}`;
      const d = downloads.get(slot);
      const i = installations.get(slot);
      return {
        ...v,
        ...(d && d.status !== "cancelled" ? { download: d } : {}),
        ...(i ? { installation: i } : {}),
      };
    }),
  });

  await page.route(`${API}/**`, async (route) => {
    if (mode === "down") return route.abort("connectionrefused");
    const method = route.request().method();
    if (method === "OPTIONS") {
      return route.fulfill({
        status: 204,
        headers: {
          ...cors,
          "Access-Control-Allow-Methods": "GET, POST, PUT, DELETE",
          "Access-Control-Allow-Headers": "*",
        },
      });
    }
    const path = new URL(route.request().url()).pathname.replace("/api/v1", "");

    const license = path.match(/^\/models\/([a-z0-9-]+)\/license-acceptance$/);
    const licensed = license ? catalogDetails.find((m) => m.key === license[1]) : undefined;
    if (license && licensed && method === "PUT") {
      const a: Schemas["LicenseAcceptance"] = {
        license_id: licensed.license.id,
        license_name: licensed.license.name,
        license_url: licensed.license.url,
        accepted_at: new Date().toISOString(),
      };
      acceptances.set(licensed.key, a);
      return route.fulfill(json(a));
    }
    if (license && licensed && method === "DELETE") {
      acceptances.delete(licensed.key);
      return route.fulfill({ status: 204, headers: cors, body: "" });
    }

    const start = path.match(/^\/models\/([a-z0-9-]+)\/versions\/([a-z0-9._-]+)\/download$/);
    if (start && method === "POST") {
      const model = catalogDetails.find((m) => m.key === start[1]);
      const version = model?.versions.find((v) => v.version === start[2]);
      if (!model || !version) return route.fulfill({ status: 404, headers: cors, body: "" });
      if (!acceptances.has(model.key)) {
        return route.fulfill({
          status: 409,
          headers: { ...cors, "Content-Type": "application/json" },
          body: JSON.stringify({
            error: {
              code: "LICENSE_NOT_ACCEPTED",
              message: "Lisans kabul edilmedi.",
              request_id: "e2e",
            },
          }),
        });
      }
      const hashed = version.files.filter((f) => f.sha256);
      const now = new Date().toISOString();
      const d: Schemas["ModelDownload"] = {
        id: `01a276eb-0000-7000-8000-${String(downloads.size + 1).padStart(12, "0")}`,
        model_key: model.key,
        model_name: model.name,
        version: version.version,
        status: "downloading",
        source_revision: version.source.revision,
        files_total: version.files.length,
        files_hashed: hashed.length,
        bytes_total: version.download_size_bytes,
        bytes_done: Math.round(version.download_size_bytes / 4),
        bytes_to_verify: hashed.reduce((n, f) => n + f.size_bytes, 0),
        bytes_verified: 0,
        speed_bps: 8_000_000,
        current_file: version.files[0]!.path,
        created_at: now,
        updated_at: now,
        started_at: now,
      };
      downloads.set(`${model.key}/${version.version}`, d);
      return route.fulfill({ ...json(d), status: 202 });
    }
    const install = path.match(/^\/models\/([a-z0-9-]+)\/versions\/([a-z0-9._-]+)\/install$/);
    if (install && method === "POST") {
      const slot = `${install[1]}/${install[2]}`;
      const d = downloads.get(slot);
      if (!d?.verified_at) {
        return route.fulfill({
          status: 409,
          headers: { ...cors, "Content-Type": "application/json" },
          body: JSON.stringify({
            error: { code: "DOWNLOAD_REQUIRED", message: "İndirme gerekli.", request_id: "e2e" },
          }),
        });
      }
      const now = new Date().toISOString();
      const base: Schemas["ModelInstallation"] = {
        id: "01a27700-0000-7000-8000-0000000000e1",
        model_key: d.model_key,
        model_name: d.model_name,
        version: d.version,
        status: "pending",
        runtime: "transformers",
        source_revision: d.source_revision,
        created_at: now,
        updated_at: now,
      };
      downloads.delete(slot);
      installations.set(slot, {
        ...base,
        status: "installed",
        python_version: "3.12.13",
        packages: [
          { name: "torch", version: "2.15.0" },
          { name: "transformers", version: "5.27.1" },
        ],
        smoke_test: {
          ok: true,
          python: "3.12.13",
          packages: { torch: "2.15.0", transformers: "5.27.1" },
          devices: { cuda: false, mps: true },
          checks: [
            { name: "imports", ok: true, detail: "torch 2.15.0" },
            { name: "config", ok: true, detail: "model_type=whisper" },
            { name: "weights", ok: true, detail: "587 tensör" },
          ],
        },
        started_at: now,
        installed_at: now,
      });
      return route.fulfill({ ...json(base), status: 202 });
    }
    const removeInstall = path.match(/^\/installations\/([0-9a-f-]+)$/);
    if (removeInstall && method === "DELETE") {
      const entry = [...installations.entries()].find(([, i]) => i.id === removeInstall[1]);
      if (!entry) return route.fulfill({ status: 404, headers: cors, body: "" });
      installations.delete(entry[0]);
      return route.fulfill({ status: 204, headers: cors, body: "" });
    }
    if (path === "/installations") return route.fulfill(json([...installations.values()]));

    const action = path.match(/^\/downloads\/([0-9a-f-]+)(?:\/(pause|resume|cancel|verify))?$/);
    if (action) {
      const entry = [...downloads.entries()].find(([, d]) => d.id === action[1]);
      if (!entry) return route.fulfill({ status: 404, headers: cors, body: "" });
      const [slot, d] = entry;
      const now = new Date().toISOString();
      const { speed_bps: _s, current_file: _c, ...idle } = d;
      if (method === "DELETE") {
        downloads.delete(slot);
        return route.fulfill({ status: 204, headers: cors, body: "" });
      }
      const next: Schemas["ModelDownload"] =
        action[2] === "pause"
          ? { ...idle, status: "paused", updated_at: now }
          : action[2] === "cancel"
            ? { ...idle, status: "cancelled", updated_at: now, finished_at: now }
            : action[2] === "resume"
              ? { ...idle, status: "pending", updated_at: now }
              : d;
      downloads.set(slot, next);
      return route.fulfill(json(next));
    }

    switch (path) {
      case "/system/health":
        return route.fulfill(json(sampleHealth));
      case "/system/resources":
        return route.fulfill(json(sampleResources));
      case "/system/engine":
        return route.fulfill(json(sampleEngine));
      case "/system/activity":
        return route.fulfill(json(sampleActivity));
      case "/events": {
        const event: Schemas["StreamEvent"] = {
          id: "e2e-1",
          type: "system.resources",
          source: "api",
          time: sampleResources.measured_at,
          data: sampleResources,
        };
        // Uzun retry: akış bittikten sonra test süresince yeniden bağlanılmaz.
        return route.fulfill({
          status: 200,
          headers: { ...cors, "Content-Type": "text/event-stream" },
          body: `retry: 600000\n\nid: e2e-1\nevent: system.resources\ndata: ${JSON.stringify(event)}\n\n`,
        });
      }
      case "/models": {
        // Taklit yalnızca görev ve cihaz filtresini uygular; filtre mantığı API testlerinde.
        const query = new URL(route.request().url()).searchParams;
        const task = query.get("task");
        const device = query.get("device") as keyof Schemas["ModelDevices"] | null;
        const accepted = (query.get("device_status") ?? "verified,claimed").split(",");
        return route.fulfill(
          json(
            catalogSummaries.filter(
              (m) =>
                (!task || m.task === task) &&
                (!device || m.versions.some((v) => accepted.includes(v.devices[device]))),
            ),
          ),
        );
      }
      default: {
        const hubCheck = path.match(/^\/models\/([a-z0-9-]+)\/hub-check$/);
        if (hubCheck && route.request().method() === "POST") {
          const model = catalogDetails.find((m) => m.key === hubCheck[1]);
          if (!model) return route.fulfill({ status: 404, headers: cors, body: "" });
          const now = new Date().toISOString();
          return route.fulfill(
            json({
              ...model,
              versions: model.versions.map((v) => ({
                ...v,
                hub: {
                  status: "verified",
                  stale: false,
                  checked_at: now,
                  last_attempt_at: now,
                  issues: [],
                  gated: "none",
                },
              })),
            } satisfies Schemas["ModelDetail"]),
          );
        }
        const found = path.startsWith("/models/")
          ? catalogDetails.find((m) => `/models/${m.key}` === path)
          : undefined;
        const detail = found ? withDownloads(found) : undefined;
        if (detail) return route.fulfill(json(detail));
        return route.fulfill({ status: 404, headers: cors, body: "" });
      }
    }
  });
}
