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
  await page.route(`${API}/**`, async (route) => {
    if (mode === "down") return route.abort("connectionrefused");
    const path = new URL(route.request().url()).pathname.replace("/api/v1", "");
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
        const detail = path.startsWith("/models/")
          ? catalogDetails.find((m) => `/models/${m.key}` === path)
          : undefined;
        if (detail) return route.fulfill(json(detail));
        return route.fulfill({ status: 404, headers: cors, body: "" });
      }
    }
  });
}
