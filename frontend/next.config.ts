import type { NextConfig } from "next";
import createNextIntlPlugin from "next-intl/plugin";

import pkg from "./package.json" with { type: "json" };

const withNextIntl = createNextIntlPlugin("./src/i18n/request.ts");

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  // Yerel uygulama: sürüm bilgisini yanıt başlıklarında göstermeyiz.
  poweredByHeader: false,
  env: {
    // Kenar çubuğundaki sürüm. Kullanıcı ayarı değil: build sırasında package.json'dan
    // koda gömülür, .env'den okunmaz (bu yüzden NEXT_PUBLIC_ öneki yok).
    BAZ_APP_VERSION: pkg.version,
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default withNextIntl(nextConfig);
