"use client";

import { useSyncExternalStore } from "react";

const subscribe = () => () => {};

/**
 * Hidrasyon sırasında `false`, sonrasında `true`. Yalnızca istemcide bilinen bir
 * değere (ör. kayıtlı tema) göre çizilen öğeler, sunucu çıktısıyla eşleşsin diye
 * hidrasyondan sonra güncellenir.
 */
export function useMounted(): boolean {
  return useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
}
