"use client";

import { useQuery } from "@tanstack/react-query";

import { fetchEngineStatus, fetchSystemHealth, fetchSystemResources } from "@/lib/api/client";

export const systemKeys = {
  health: ["system", "health"] as const,
  resources: ["system", "resources"] as const,
  engine: ["system", "engine"] as const,
};

/** Servis durumu: 10 sn'de bir yenilenir. */
export function useSystemHealth() {
  return useQuery({
    queryKey: systemKeys.health,
    queryFn: () => fetchSystemHealth(),
    refetchInterval: 10_000,
  });
}

/**
 * Kaynak ölçümü. İlk değer HTTP ile alınır; sonrasını SSE akışı (EventStreamProvider)
 * önbelleğe yazar. Akış koptuğunda 10 sn'lik yoklama yedek olarak devreye girer.
 */
export function useSystemResources({ live }: { live: boolean }) {
  return useQuery({
    queryKey: systemKeys.resources,
    queryFn: () => fetchSystemResources(),
    refetchInterval: live ? false : 10_000,
  });
}

/** Engine durumu ve cihazları: 15 sn'de bir. */
export function useEngineStatus() {
  return useQuery({
    queryKey: systemKeys.engine,
    queryFn: () => fetchEngineStatus(),
    refetchInterval: 15_000,
  });
}
