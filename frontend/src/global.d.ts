import type messages from "./i18n/messages/tr.json";
import type { routing } from "./i18n/routing";

// Çeviri anahtarları tr.json'dan tiplenir: olmayan bir anahtar derleme hatası verir.
declare module "next-intl" {
  interface AppConfig {
    Locale: (typeof routing.locales)[number];
    Messages: typeof messages;
  }
}
