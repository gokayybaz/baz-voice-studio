import { render, type RenderOptions } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactElement, ReactNode } from "react";

import en from "@/i18n/messages/en.json";
import tr from "@/i18n/messages/tr.json";

const catalogs = { tr, en } as const;

/** Bileşeni gerçek çeviri dosyalarıyla render eder (rerender'da sağlayıcı korunur). */
export function renderWithIntl(
  ui: ReactElement,
  { locale = "tr", ...options }: Omit<RenderOptions, "wrapper"> & { locale?: "tr" | "en" } = {},
) {
  function Wrapper({ children }: { children: ReactNode }) {
    return (
      <NextIntlClientProvider
        locale={locale}
        messages={catalogs[locale]}
        timeZone="Europe/Istanbul"
      >
        {children}
      </NextIntlClientProvider>
    );
  }
  return render(ui, { wrapper: Wrapper, ...options });
}
