import type {
  CommercialUse,
  ComputeDevice,
  DeviceStatus,
  LanguageSupport,
  ModelFilters,
  ModelTask,
} from "@/lib/api/client";

/** Sözleşmedeki enum değerleri (contracts/openapi.yaml). Sıra, arayüzdeki sıradır. */
export const TASKS = [
  "tts",
  "stt",
  "voice_conversion",
  "enhancement",
  "separation",
  "vad",
] as const satisfies readonly ModelTask[];
export const LANGUAGE_SUPPORTS = [
  "official",
  "community",
  "experimental",
  "unverified",
] as const satisfies readonly LanguageSupport[];
export const DEVICES = ["mps", "mlx", "cuda", "cpu"] as const satisfies readonly ComputeDevice[];
export const DEVICE_STATUSES = [
  "verified",
  "claimed",
  "untested",
  "unsupported",
] as const satisfies readonly DeviceStatus[];
export const COMMERCIAL_USES = [
  "allowed",
  "not_allowed",
  "unknown",
] as const satisfies readonly CommercialUse[];

/** API'nin varsayılanı: test edilmemiş model bir cihazla "uyumlu" listelenmez. */
export const DEFAULT_DEVICE_STATUS: DeviceStatus[] = ["verified", "claimed"];
/** "Test edilmemişleri de göster" seçildiğinde. Çalışmadığı bilinenler yine gösterilmez. */
export const WITH_UNTESTED: DeviceStatus[] = ["verified", "claimed", "untested"];

const LANGUAGE_PATTERN = /^[a-z]{2,3}(-[a-z0-9]{2,8})?$/;
const MAX_QUERY = 100;

const pick = <T extends string>(allowed: readonly T[], value: string | null): T | undefined =>
  allowed.find((a) => a === value);

function pickList<T extends string>(allowed: readonly T[], value: string | null): T[] | undefined {
  if (!value) return undefined;
  const parts = value.split(",").map((p) => p.trim());
  const valid = parts.filter((p): p is T => allowed.some((a) => a === p));
  // Biri bile geçersizse liste yok sayılır: yarım bir filtre yanlış sonuç verirdi.
  return valid.length === parts.length && valid.length > 0 ? [...new Set(valid)] : undefined;
}

/**
 * Adres çubuğundaki parametrelerden API filtresi. Geçersiz ya da eksik bağımlı
 * değerler atılır; elle düzenlenmiş bir adres API'den 400 almaz, filtresiz kalır.
 */
export function filtersFromParams(params: URLSearchParams): ModelFilters {
  const filters: ModelFilters = {};
  const task = pick(TASKS, params.get("task"));
  if (task) filters.task = task;

  const language = params.get("language")?.trim().toLowerCase();
  if (language && LANGUAGE_PATTERN.test(language)) {
    filters.language = language;
    const support = pickList(LANGUAGE_SUPPORTS, params.get("language_support"));
    if (support) filters.language_support = support;
  }

  const device = pick(DEVICES, params.get("device"));
  if (device) {
    filters.device = device;
    const status = pickList(DEVICE_STATUSES, params.get("device_status"));
    if (status) filters.device_status = status;
  }

  const commercial = pick(COMMERCIAL_USES, params.get("commercial_use"));
  if (commercial) filters.commercial_use = commercial;

  const q = params.get("q")?.trim();
  if (q) filters.q = [...q].slice(0, MAX_QUERY).join("");
  return filters;
}

/** API filtresinden adres parametreleri; `extra` (ör. seçili model) korunur. Sıra sabittir. */
export function paramsFromFilters(
  filters: ModelFilters,
  extra: Record<string, string | undefined> = {},
): URLSearchParams {
  const params = new URLSearchParams();
  const set = (name: string, value: string | string[] | undefined) => {
    if (value === undefined || value.length === 0) return;
    params.set(name, Array.isArray(value) ? value.join(",") : value);
  };
  set("q", filters.q);
  set("task", filters.task);
  set("language", filters.language);
  set("language_support", filters.language_support);
  set("device", filters.device);
  set("device_status", filters.device_status);
  set("commercial_use", filters.commercial_use);
  for (const [name, value] of Object.entries(extra)) set(name, value);
  return params;
}

export function hasActiveFilters(filters: ModelFilters): boolean {
  return Object.values(filters).some((v) => v !== undefined);
}

/** Filtre test edilmemiş modelleri de kapsıyor mu (cihaz seçiliyken). */
export function includesUntested(filters: ModelFilters): boolean {
  return (filters.device_status ?? DEFAULT_DEVICE_STATUS).includes("untested");
}
