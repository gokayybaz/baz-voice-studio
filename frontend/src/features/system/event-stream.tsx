"use client";

import { useQueryClient } from "@tanstack/react-query";
import { createContext, type ReactNode, useContext, useEffect, useState } from "react";

import { applyDownload, applyInstallation } from "@/features/models/queries";
import {
  eventsUrl,
  type ModelDownload,
  type ModelInstallation,
  type Resources,
  type StreamEvent,
} from "@/lib/api/client";

import { systemKeys } from "./queries";

/** connecting: ilk bağlantı · open: canlı · reconnecting: koptu, tarayıcı yeniden deniyor */
export type StreamState = "connecting" | "open" | "reconnecting";

const StreamStateContext = createContext<StreamState>("connecting");

export function useStreamState(): StreamState {
  return useContext(StreamStateContext);
}

/**
 * Uygulama başına tek bir SSE bağlantısı. `system.resources` olayları sorgu
 * önbelleğine yazılır; diğer olaylar ilgili sorguları geçersiz kılar.
 * Tarayıcı bağlantı koparsa kendisi yeniden bağlanır (sunucu `retry: 3000` gönderir).
 */
export function EventStreamProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [state, setState] = useState<StreamState>("connecting");

  useEffect(() => {
    const source = new EventSource(eventsUrl());
    source.onopen = () => setState("open");
    source.onerror = () => setState("reconnecting");

    source.addEventListener("system.resources", (message) => {
      try {
        const event = JSON.parse((message as MessageEvent<string>).data) as StreamEvent;
        queryClient.setQueryData<Resources>(systemKeys.resources, event.data as Resources);
      } catch {
        // Bozuk mesaj: bir sonraki ölçüm bekler.
      }
    });
    source.addEventListener("model.download.updated", (message) => {
      try {
        const event = JSON.parse((message as MessageEvent<string>).data) as StreamEvent;
        const download = event.data as ModelDownload;
        applyDownload(queryClient, download.model_key, download.version, download);
      } catch {
        // Bozuk mesaj: bir sonraki ilerleme olayı bekler.
      }
    });
    source.addEventListener("model.installation.updated", (message) => {
      try {
        const event = JSON.parse((message as MessageEvent<string>).data) as StreamEvent;
        applyInstallation(queryClient, event.data as ModelInstallation);
      } catch {
        // Bozuk mesaj: bir sonraki adım olayı bekler.
      }
    });
    source.addEventListener("system.ping.completed", () => {
      void queryClient.invalidateQueries({ queryKey: systemKeys.health });
    });

    return () => source.close();
  }, [queryClient]);

  return <StreamStateContext.Provider value={state}>{children}</StreamStateContext.Provider>;
}
