"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { type QueryClient } from "@tanstack/react-query";

import {
  acceptModelLicense,
  ApiError,
  changeDownload,
  checkModelHub,
  deleteDownload,
  type DownloadAction,
  fetchModel,
  fetchModels,
  type ModelDetail,
  type ModelDownload,
  type ModelFilters,
  revokeModelLicense,
  startModelDownload,
} from "@/lib/api/client";

export const modelKeys = {
  list: (filters: ModelFilters) => ["models", "list", filters] as const,
  detail: (key: string) => ["models", "detail", key] as const,
};

/**
 * Katalog yalnızca API açılışında değişir (registry senkronu); periyodik yenileme
 * yok. Filtre değişirken önceki sonuç ekranda kalır, liste boşalıp dolmaz.
 */
export function useModels(filters: ModelFilters) {
  return useQuery({
    queryKey: modelKeys.list(filters),
    queryFn: () => fetchModels(filters),
    placeholderData: keepPreviousData,
    staleTime: 60_000,
  });
}

/** Olmayan model (404) yeniden denenmez. */
export function useModel(key: string | undefined) {
  return useQuery({
    queryKey: modelKeys.detail(key ?? ""),
    queryFn: () => fetchModel(key ?? ""),
    enabled: !!key,
    staleTime: 60_000,
    retry: (count, error) => !(error instanceof ApiError && error.status === 404) && count < 2,
  });
}

/** Hugging Face karşılaştırması; yanıt (güncel ayrıntı) önbelleğe yazılır. */
export function useCheckModelHub(key: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => checkModelHub(key),
    onSuccess: (detail) => client.setQueryData(modelKeys.detail(key), detail),
  });
}

/**
 * İndirme durumunu ayrıntı önbelleğindeki sürüme yazar. İptal edilen ya da
 * silinen (`null`) indirme sürümden kalkar; API de iptal edilenleri döndürmez.
 * Daha eski bir olay (sıra dışı gelen SSE) yenisinin üzerine yazmaz.
 */
export function applyDownload(
  client: QueryClient,
  modelKey: string,
  version: string,
  download: ModelDownload | null,
) {
  client.setQueryData<ModelDetail>(modelKeys.detail(modelKey), (detail) => {
    if (!detail) return detail;
    return {
      ...detail,
      versions: detail.versions.map((v) => {
        if (v.version !== version) return v;
        const current = v.download;
        if (
          download &&
          current &&
          current.id === download.id &&
          current.updated_at > download.updated_at
        ) {
          return v;
        }
        if (!download || download.status === "cancelled") {
          if (download && current && current.id !== download.id) return v;
          const { download: _removed, ...rest } = v;
          return rest;
        }
        return { ...v, download };
      }),
    };
  });
}

export function useStartDownload(modelKey: string, version: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => startModelDownload(modelKey, version),
    onSuccess: (d) => applyDownload(client, modelKey, version, d),
  });
}

export function useChangeDownload(download: ModelDownload) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (action: DownloadAction) => changeDownload(download.id, action),
    onSuccess: (d) => applyDownload(client, d.model_key, d.version, d),
  });
}

/** Lisans kabulü; yanıt ayrıntı önbelleğine yazılır. */
export function useAcceptLicense(modelKey: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => acceptModelLicense(modelKey),
    onSuccess: (acceptance) =>
      client.setQueryData<ModelDetail>(modelKeys.detail(modelKey), (detail) =>
        detail ? { ...detail, license_acceptance: acceptance } : detail,
      ),
  });
}

export function useRevokeLicense(modelKey: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => revokeModelLicense(modelKey),
    onSuccess: () =>
      client.setQueryData<ModelDetail>(modelKeys.detail(modelKey), (detail) => {
        if (!detail) return detail;
        const { license_acceptance: _revoked, ...rest } = detail;
        return rest;
      }),
  });
}

export function useDeleteDownload(download: ModelDownload) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: () => deleteDownload(download.id),
    onSuccess: () => applyDownload(client, download.model_key, download.version, null),
  });
}
