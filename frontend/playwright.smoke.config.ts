import { defineConfig, devices } from "@playwright/test";

/**
 * Smoke testi: taklit yok. API (8410) ve AI engine (8420) çalışıyor olmalı;
 * `make smoke` hepsini başlatır. Web, API'nin CORS izin verdiği 3410'da çalışır.
 */
const PORT = 3410;
const baseURL = `http://localhost:${PORT}`;

export default defineConfig({
  testDir: "./e2e/smoke",
  forbidOnly: !!process.env.CI,
  retries: 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: { baseURL, locale: "tr-TR", trace: "retain-on-failure" },
  projects: [
    {
      name: "smoke",
      use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } },
    },
  ],
  webServer: {
    command: `pnpm exec next start --hostname localhost --port ${PORT}`,
    url: baseURL,
    reuseExistingServer: false,
    timeout: 60_000,
    env: { NEXT_TELEMETRY_DISABLED: "1" },
  },
});
