/**
 * Tipli BAZ Voice Studio API istemcisi.
 *
 * Tipler `contracts/openapi.yaml` dosyasından üretilir (`pnpm api:generate`);
 * sözleşme değişip tipler yeniden üretilmezse `make contracts-check` başarısız olur.
 */
import createClient from "openapi-fetch";

import type { components, paths } from "./schema.gen";

export type Health = components["schemas"]["Health"];
export type CheckResult = components["schemas"]["CheckResult"];
export type HealthStatus = components["schemas"]["HealthStatus"];
export type ErrorBody = components["schemas"]["ErrorBody"];
export type Resources = components["schemas"]["Resources"];
export type MemoryPressure = components["schemas"]["MemoryPressure"];
export type EngineStatus = components["schemas"]["EngineStatus"];
export type StreamEvent = components["schemas"]["StreamEvent"];
export type ActivityEvent = components["schemas"]["ActivityEvent"];

/** Varsayılan API adresi; `NEXT_PUBLIC_BAZ_API_URL` ile değiştirilir (frontend/.env.local). */
export const DEFAULT_API_URL = "http://127.0.0.1:8410/api/v1";

export function apiBaseUrl(): string {
  return process.env.NEXT_PUBLIC_BAZ_API_URL || DEFAULT_API_URL;
}

export type ApiClient = ReturnType<typeof createClient<paths>>;

export function createApiClient(
  options: { baseUrl?: string; fetch?: typeof fetch } = {},
): ApiClient {
  return createClient<paths>({
    baseUrl: options.baseUrl ?? apiBaseUrl(),
    ...(options.fetch ? { fetch: options.fetch } : {}),
  });
}

/** API'nin standart hata yanıtı ya da ağ hatası. */
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly code: string,
    readonly requestId?: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

function isErrorResponse(value: unknown): value is { error: ErrorBody } {
  return typeof value === "object" && value !== null && "error" in value;
}

/**
 * Sistem sağlık raporunu döndürür. Kritik bir bağımlılık düştüğünde API 503
 * ile yine bir rapor döner (`status: "down"`); bu bir hata değil, rapordur.
 */
export async function fetchSystemHealth(client: ApiClient = createApiClient()): Promise<Health> {
  let result;
  try {
    result = await client.GET("/system/health");
  } catch {
    throw new ApiError("API'ye ulaşılamadı. Backend çalışıyor mu?", 0, "NETWORK_ERROR");
  }
  const { data, error, response } = result;
  if (data) return data.data;
  if (error && "data" in error) return error.data;
  if (isErrorResponse(error)) {
    throw new ApiError(
      error.error.message,
      response.status,
      error.error.code,
      error.error.request_id,
    );
  }
  throw new ApiError(
    `Beklenmeyen API yanıtı (HTTP ${response.status})`,
    response.status,
    "UNEXPECTED_RESPONSE",
  );
}

const NETWORK_ERROR_MESSAGE = "API'ye ulaşılamadı. Backend çalışıyor mu?";

/** Başarılı yanıtın `data` alanını döndürür; hata zarfını ApiError'a çevirir. */
async function unwrap<T>(
  request: () => Promise<{ data?: { data: T }; error?: unknown; response: Response }>,
): Promise<T> {
  let result;
  try {
    result = await request();
  } catch {
    throw new ApiError(NETWORK_ERROR_MESSAGE, 0, "NETWORK_ERROR");
  }
  const { data, error, response } = result;
  if (data) return data.data;
  if (isErrorResponse(error)) {
    throw new ApiError(
      error.error.message,
      response.status,
      error.error.code,
      error.error.request_id,
    );
  }
  throw new ApiError(
    `Beklenmeyen API yanıtı (HTTP ${response.status})`,
    response.status,
    "UNEXPECTED_RESPONSE",
  );
}

/** Son kaynak ölçümü. İlk ölçümden önce API 503 SERVICE_UNAVAILABLE döner. */
export function fetchSystemResources(client: ApiClient = createApiClient()): Promise<Resources> {
  return unwrap(() => client.GET("/system/resources"));
}

/** AI engine durumu; engine kapalıyken de başarılı yanıt döner (`status` nedeni söyler). */
export function fetchEngineStatus(client: ApiClient = createApiClient()): Promise<EngineStatus> {
  return unwrap(() => client.GET("/system/engine"));
}

/** Canlı olay akışının adresi (Server-Sent Events). */
export function eventsUrl(): string {
  return `${apiBaseUrl()}/events`;
}

/** Kalıcı sistem olay kaydı, yeniden eskiye (1–50). */
export function fetchSystemActivity(
  limit = 10,
  client: ApiClient = createApiClient(),
): Promise<ActivityEvent[]> {
  return unwrap(() => client.GET("/system/activity", { params: { query: { limit } } }));
}
