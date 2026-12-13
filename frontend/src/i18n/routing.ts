import { defineRouting } from "next-intl/routing";

/**
 * Diller ve adres yapısı (ADR-021).
 * - Türkçe varsayılan ve öneksiz: /models/explore
 * - İngilizce önekli: /en/models/explore
 * - Tarayıcı diline göre otomatik yönlendirme yok; dil, kullanıcı seçimiyle değişir.
 */
export const routing = defineRouting({
  locales: ["tr", "en"],
  defaultLocale: "tr",
  localePrefix: "as-needed",
  localeDetection: false,
});

export type Locale = (typeof routing.locales)[number];
