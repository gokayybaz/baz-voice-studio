"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";

/** Sunucu durumu TanStack Query'de (docs/architecture/frontend.md §2). */
export function QueryProvider({ children }: { children: ReactNode }) {
  const [client] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            // Yerel API: hata çoğunlukla "servis kapalı" demektir; uzun yeniden deneme beklemesi yok.
            retry: 1,
            refetchOnWindowFocus: true,
            staleTime: 5_000,
          },
        },
      }),
  );
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}
