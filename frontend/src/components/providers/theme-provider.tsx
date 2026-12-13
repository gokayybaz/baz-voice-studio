"use client";

import { ThemeProvider as NextThemesProvider } from "next-themes";
import type { ReactNode } from "react";

/**
 * Tema altyapısı: <html> üzerinde `dark` sınıfı. Varsayılan koyu; sistem teması
 * izlenmez (dark-first). Tema değiştirici arayüzü Spike 01.09'da eklenir.
 */
export function ThemeProvider({ children }: { children: ReactNode }) {
  return (
    <NextThemesProvider
      attribute="class"
      defaultTheme="dark"
      enableSystem={false}
      disableTransitionOnChange
    >
      {children}
    </NextThemesProvider>
  );
}
