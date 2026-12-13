"use client";

import { useSyncExternalStore } from "react";

/** CSS medya sorgusunu izler. Sunucuda `serverValue` döner. */
export function useMediaQuery(query: string, serverValue = false): boolean {
  return useSyncExternalStore(
    (onChange) => {
      const mql = window.matchMedia(query);
      mql.addEventListener("change", onChange);
      return () => mql.removeEventListener("change", onChange);
    },
    () => window.matchMedia(query).matches,
    () => serverValue,
  );
}

/** Masaüstü düzeni: kenar çubuğu ve sağ panel sabit (≥ 1024 px). */
export const DESKTOP_QUERY = "(min-width: 1024px)";
