import type {
  ComputeDevice,
  DeviceStatus,
  LanguageSupport,
  ModelSummary,
  ModelVersionSummary,
} from "@/lib/api/client";

import { DEVICES, DEVICE_STATUSES, LANGUAGE_SUPPORTS } from "./filters";

/** Sıralar güçlüden zayıfa: sözleşmedeki enum sırası. */
const rank = <T extends string>(order: readonly T[], value: T) => order.indexOf(value);

/** Kod bu dile mi ait: `tr`, `tr-tr` → tr. */
export const isLanguage = (code: string, language: string) =>
  code === language || code.startsWith(`${language}-`);

/** Etkin sürümler arasında bir dilin en güçlü destek seviyesi; desteklenmiyorsa undefined. */
export function bestLanguageSupport(
  versions: Pick<ModelVersionSummary, "languages">[],
  language: string,
): LanguageSupport | undefined {
  let best: LanguageSupport | undefined;
  for (const v of versions) {
    for (const l of v.languages) {
      if (!isLanguage(l.code, language)) continue;
      if (!best || rank(LANGUAGE_SUPPORTS, l.support) < rank(LANGUAGE_SUPPORTS, best)) {
        best = l.support;
      }
    }
  }
  return best;
}

/** Sürümlerde geçen farklı dil kodları, katalogdaki sırayla. */
export function languageCodes(versions: Pick<ModelVersionSummary, "languages">[]): string[] {
  return [...new Set(versions.flatMap((v) => v.languages.map((l) => l.code)))];
}

/** Her cihaz için sürümler arasındaki en güçlü durum. Sürüm yoksa hepsi "untested". */
export function bestDeviceStatuses(
  versions: Pick<ModelVersionSummary, "devices">[],
): Record<ComputeDevice, DeviceStatus> {
  const result = Object.fromEntries(DEVICES.map((d) => [d, "untested"])) as Record<
    ComputeDevice,
    DeviceStatus
  >;
  for (const device of DEVICES) {
    const statuses = versions.map((v) => v.devices[device]);
    if (statuses.length === 0) continue;
    result[device] = statuses.reduce((a, b) =>
      rank(DEVICE_STATUSES, b) < rank(DEVICE_STATUSES, a) ? b : a,
    );
  }
  return result;
}

/** Kartta gösterilecek cihaz özeti: doğrulanan ve yazarın desteklediğini söylediği cihazlar. */
export function deviceSummary(model: Pick<ModelSummary, "versions">) {
  const statuses = bestDeviceStatuses(model.versions);
  const by = (status: DeviceStatus) => DEVICES.filter((d) => statuses[d] === status);
  return { verified: by("verified"), claimed: by("claimed") };
}

/** Tüm katalogdaki dil kodları (dil filtresinin seçenekleri). */
export function catalogLanguages(models: Pick<ModelSummary, "versions">[]): string[] {
  return [...new Set(models.flatMap((m) => languageCodes(m.versions)))];
}

/** Dil adı arayüz dilinde (`tr` → "Türkçe"); tarayıcı tanımıyorsa kodun kendisi. */
export function languageName(code: string, locale: string): string {
  try {
    const name = new Intl.DisplayNames([locale], { type: "language", fallback: "none" }).of(code);
    return name ? name.charAt(0).toLocaleUpperCase(locale) + name.slice(1) : code;
  } catch {
    return code;
  }
}
