"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import {
  ApiError,
  checkModelHub,
  fetchModel,
  fetchModels,
  type ModelFilters,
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
