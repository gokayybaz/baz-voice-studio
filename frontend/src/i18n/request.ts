import { locale as rootLocale } from "next/root-params";
import { hasLocale } from "next-intl";
import { getRequestConfig } from "next-intl/server";

import { routing } from "./routing";

/**
 * Dil, kök segmentten (`app/[locale]`) `next/root-params` ile okunur. Böylece istek
 * başlıklarına bakılmaz ve tüm sayfalar statik üretilebilir (cacheComponents).
 * `getTranslations({ locale })` gibi açıkça verilen dil önceliklidir.
 */
export default getRequestConfig(async ({ locale: explicit }) => {
  const requested = explicit ?? (await rootLocale());
  const locale = hasLocale(routing.locales, requested) ? requested : routing.defaultLocale;
  return {
    locale,
    messages: (await import(`./messages/${locale}.json`)).default,
    timeZone: "Europe/Istanbul",
  };
});
