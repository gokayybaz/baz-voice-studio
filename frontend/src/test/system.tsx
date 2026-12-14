import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";

import { TooltipProvider } from "@/components/ui/tooltip";
import { EventStreamProvider } from "@/features/system/event-stream";
import type { ActivityEvent, EngineStatus, Health, Resources } from "@/lib/api/client";

import { renderWithIntl } from "./intl";

/** Test için yönlendirilebilir EventSource (`vi.stubGlobal("EventSource", FakeEventSource)`). */
export class FakeEventSource {
  static last: FakeEventSource | undefined;
  static readonly CLOSED = 2;
  readyState = 0;
  onopen: (() => void) | null = null;
  onerror: (() => void) | null = null;
  listeners = new Map<string, (e: MessageEvent<string>) => void>();
  constructor(readonly url: string) {
    FakeEventSource.last = this;
  }
  addEventListener(type: string, fn: (e: MessageEvent<string>) => void) {
    this.listeners.set(type, fn);
  }
  close() {
    this.readyState = 2;
  }
  emit(type: string, data: unknown) {
    this.listeners.get(type)?.({ data: JSON.stringify(data) } as MessageEvent<string>);
  }
}

export const sampleHealth: Health = {
  status: "degraded",
  service: "baz-api",
  version: "0.1.0",
  commit: "abc",
  started_at: "2026-12-13T10:00:00Z",
  uptime_seconds: 7500,
  checks: [
    { name: "postgres", status: "ok", critical: true, latency_ms: 1.2 },
    { name: "engine", status: "fail", critical: false, latency_ms: 2000, error: "zaman aşımı" },
  ],
};

export function sampleResources(overrides: Partial<Resources> = {}): Resources {
  return {
    measured_at: "2026-12-13T12:00:00Z",
    sample_interval_ms: 2000,
    cpu: {
      usage_percent: 12.5,
      logical_cores: 14,
      physical_cores: 14,
      model: "Apple M4 Pro",
      load_average: { one: 2.5, five: 2, fifteen: 1.5 },
    },
    memory: {
      total_bytes: 25769803776,
      used_bytes: 15461882265,
      available_bytes: 10307921511,
      used_percent: 60,
      swap_total_bytes: 3221225472,
      swap_used_bytes: 1073741824,
      pressure: "warning",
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
        reason: "macOS'ta GPU kullanımı yalnızca yönetici yetkisiyle okunabilir.",
      },
    ],
    ...overrides,
  };
}

export const sampleEngine: EngineStatus = {
  status: "ok",
  version: "0.1.0",
  preferred_device: "mps",
  backends: [
    { name: "mps", available: true, reason: null },
    { name: "cuda", available: false, reason: "Bu makinede NVIDIA GPU yok." },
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

export const sampleActivity: ActivityEvent[] = [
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
    level: "WARN",
    source: "worker",
    code: "queue.backlog",
    message: "Kuyrukta bekleyen iş birikti.",
    created_at: "2026-12-13T11:00:00Z",
  },
];

/** Sorgu istemcisi + ipucu + SSE sağlayıcısıyla render. */
export function renderWithQuery(ui: ReactNode, { locale }: { locale?: "tr" | "en" } = {}) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const result = renderWithIntl(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <EventStreamProvider>{ui}</EventStreamProvider>
      </TooltipProvider>
    </QueryClientProvider>,
    { locale },
  );
  return { ...result, client };
}
