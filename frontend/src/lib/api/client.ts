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
export type ModelTask = components["schemas"]["ModelTask"];
export type LanguageSupport = components["schemas"]["LanguageSupport"];
export type ComputeDevice = components["schemas"]["ComputeDevice"];
export type DeviceStatus = components["schemas"]["DeviceStatus"];
export type CommercialUse = components["schemas"]["CommercialUse"];
export type ModelSummary = components["schemas"]["ModelSummary"];
export type ModelDetail = components["schemas"]["ModelDetail"];
export type ModelVersionSummary = components["schemas"]["ModelVersionSummary"];
export type ModelVersionDetail = components["schemas"]["ModelVersionDetail"];
export type HubCheck = components["schemas"]["HubCheck"];
export type HubIssue = components["schemas"]["HubIssue"];
export type ModelDownload = components["schemas"]["ModelDownload"];
export type DownloadStatus = components["schemas"]["DownloadStatus"];
export type LicenseAcceptance = components["schemas"]["LicenseAcceptance"];
export type ModelInstallation = components["schemas"]["ModelInstallation"];
export type InstallationStatus = components["schemas"]["InstallationStatus"];
export type InstallationPhase = components["schemas"]["InstallationPhase"];
export type ModelFilters = NonNullable<paths["/models"]["get"]["parameters"]["query"]>;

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

/**
 * Katalogdaki modeller, filtreli. Liste parametreleri sözleşmedeki gibi virgülle
 * ayrılarak gönderilir (`device_status=verified,claimed`), tekrar eden parametre olarak değil.
 */
export function fetchModels(
  filters: ModelFilters = {},
  client: ApiClient = createApiClient(),
): Promise<ModelSummary[]> {
  return unwrap(() =>
    client.GET("/models", {
      params: { query: filters },
      querySerializer: { array: { style: "form", explode: false } },
    }),
  );
}

/** Tek modelin ayrıntısı (kaldırılmış sürümler dahil). Olmayan model: ApiError 404. */
export function fetchModel(
  key: string,
  client: ApiClient = createApiClient(),
): Promise<ModelDetail> {
  return unwrap(() => client.GET("/models/{key}", { params: { path: { key } } }));
}

/**
 * Modelin etkin sürümlerini Hugging Face Hub ile karşılaştırır ve güncellenmiş
 * ayrıntıyı döndürür. Hub'a ulaşılamaması hata değildir: sürümün `hub.last_error`
 * alanında görünür.
 */
export function checkModelHub(
  key: string,
  client: ApiClient = createApiClient(),
): Promise<ModelDetail> {
  return unwrap(() => client.POST("/models/{key}/hub-check", { params: { path: { key } } }));
}

/** Sürümün indirilmesini başlatır (202). İlerleme `model.download.updated` olaylarıyla gelir. */
export function startModelDownload(
  key: string,
  version: string,
  client: ApiClient = createApiClient(),
): Promise<ModelDownload> {
  return unwrap(() =>
    client.POST("/models/{key}/versions/{version}/download", {
      params: { path: { key, version } },
    }),
  );
}

export type DownloadAction = "pause" | "resume" | "cancel" | "verify";

/**
 * İndirmeyi duraklatır, devam ettirir, iptal eder (dosyalar silinir) ya da
 * tamamlanmış indirmeyi yeniden doğrulatır.
 */
export function changeDownload(
  id: string,
  action: DownloadAction,
  client: ApiClient = createApiClient(),
): Promise<ModelDownload> {
  const params = { params: { path: { id } } };
  return unwrap(() => {
    switch (action) {
      case "pause":
        return client.POST("/downloads/{id}/pause", params);
      case "resume":
        return client.POST("/downloads/{id}/resume", params);
      case "cancel":
        return client.POST("/downloads/{id}/cancel", params);
      case "verify":
        return client.POST("/downloads/{id}/verify", params);
    }
  });
}

/** Modelin güncel lisansını kabul eder; indirme başlatmak ve sürdürmek bunu gerektirir. */
export function acceptModelLicense(
  key: string,
  client: ApiClient = createApiClient(),
): Promise<LicenseAcceptance> {
  return unwrap(() =>
    client.PUT("/models/{key}/license-acceptance", { params: { path: { key } } }),
  );
}

/** Lisans kabulünü geri alır (204). */
export function revokeModelLicense(key: string, client: ApiClient = createApiClient()) {
  return noContent(() =>
    client.DELETE("/models/{key}/license-acceptance", { params: { path: { key } } }),
  );
}

/** Tamamlanmış ya da iptal edilmiş indirmeyi dosyalarıyla siler (204). */
export function deleteDownload(id: string, client: ApiClient = createApiClient()) {
  return noContent(() => client.DELETE("/downloads/{id}", { params: { path: { id } } }));
}

/**
 * Doğrulanmış indirmeyi kurar (202): izole Python ortamı, duman testi, dosyaların
 * yerleştirilmesi. Adımlar `model.installation.updated` olaylarıyla gelir.
 */
export function startModelInstall(
  key: string,
  version: string,
  client: ApiClient = createApiClient(),
): Promise<ModelInstallation> {
  return unwrap(() =>
    client.POST("/models/{key}/versions/{version}/install", {
      params: { path: { key, version } },
    }),
  );
}

/** Kurulumlar, en yeniden eskiye. */
export function fetchInstallations(
  client: ApiClient = createApiClient(),
): Promise<ModelInstallation[]> {
  return unwrap(() => client.GET("/installations"));
}

/** Başarısız kurulumu yeniden kuyruğa alır. */
export function retryInstallation(
  id: string,
  client: ApiClient = createApiClient(),
): Promise<ModelInstallation> {
  return unwrap(() => client.POST("/installations/{id}/retry", { params: { path: { id } } }));
}

/** Kurulumu ortamı ve dosyalarıyla kaldırır (204). */
export function removeInstallation(id: string, client: ApiClient = createApiClient()) {
  return noContent(() => client.DELETE("/installations/{id}", { params: { path: { id } } }));
}

/** Gövdesiz (204) yanıt bekleyen istek; hata gövdesi ApiError'a dönüşür. */
async function noContent(
  request: () => Promise<{ error?: unknown; response: Response }>,
): Promise<void> {
  let result;
  try {
    result = await request();
  } catch {
    throw new ApiError(NETWORK_ERROR_MESSAGE, 0, "NETWORK_ERROR");
  }
  if (result.response.ok) return;
  const { error, response } = result;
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
