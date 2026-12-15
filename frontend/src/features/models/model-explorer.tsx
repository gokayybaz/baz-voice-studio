"use client";

import { ChevronDownIcon, CompassIcon, SearchIcon, XIcon } from "lucide-react";
import { useSearchParams } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { type ComponentProps, useEffect, useEffectEvent, useId, useMemo, useState } from "react";

import { EmptyState } from "@/components/feedback/empty-state";
import { ErrorState } from "@/components/feedback/error-state";
import { InspectorPanel } from "@/components/layout/inspector";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { ApiError, type ModelFilters } from "@/lib/api/client";
import { cn } from "@/lib/utils";
import { useUiStore } from "@/stores/ui";

import {
  COMMERCIAL_USES,
  DEVICES,
  filtersFromParams,
  hasActiveFilters,
  includesUntested,
  paramsFromFilters,
  TASKS,
  WITH_UNTESTED,
} from "./filters";
import { ModelCard } from "./model-card";
import { ModelDetailPanel } from "./model-detail";
import { useModels } from "./queries";
import { catalogLanguages, languageName } from "./summary";

const SEARCH_DEBOUNCE_MS = 300;

/** Yerel `<select>`: klavye ve ekran okuyucu desteği tarayıcıdan gelir. */
function NativeSelect({ className, children, ...props }: ComponentProps<"select">) {
  return (
    <div className="relative">
      <select
        className={cn(
          "h-9 w-full appearance-none rounded-md border border-input bg-transparent pr-8 pl-3 text-sm shadow-xs outline-none dark:bg-input/30",
          "focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50",
          "[&>option]:bg-popover [&>option]:text-popover-foreground",
          className,
        )}
        {...props}
      >
        {children}
      </select>
      <ChevronDownIcon
        aria-hidden="true"
        className="pointer-events-none absolute top-1/2 right-2.5 size-4 -translate-y-1/2 text-muted-foreground"
      />
    </div>
  );
}

function SwitchField({
  label,
  hint,
  checked,
  disabled,
  onChange,
}: {
  label: string;
  hint: string;
  checked: boolean;
  disabled: boolean;
  onChange: (checked: boolean) => void;
}) {
  const id = useId();
  return (
    <div
      className="flex items-center gap-2"
      data-disabled={disabled}
      title={disabled ? hint : undefined}
    >
      <Switch
        id={id}
        size="sm"
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
        aria-describedby={disabled ? `${id}-hint` : undefined}
      />
      <Label htmlFor={id} className="text-xs font-normal">
        {label}
      </Label>
      {disabled ? (
        <span id={`${id}-hint`} className="sr-only">
          {hint}
        </span>
      ) : null}
    </div>
  );
}

/**
 * Adres çubuğu filtrelerin tek kaynağıdır: paylaşılabilir, yenilemede korunur.
 * `history.replaceState`, Next.js yönlendiricisiyle eşgüdümlüdür (useSearchParams güncellenir).
 */
function useExplorerUrl() {
  const searchParams = useSearchParams();
  const filters = useMemo(() => filtersFromParams(searchParams), [searchParams]);
  const selected = searchParams.get("model") ?? undefined;

  const write = (next: ModelFilters, model: string | undefined) => {
    const query = paramsFromFilters(next, { model }).toString();
    window.history.replaceState(null, "", query ? `?${query}` : window.location.pathname);
  };
  return {
    filters,
    selected,
    setFilters: (next: ModelFilters) => write(next, selected),
    select: (model: string | undefined) => write(filters, model),
  };
}

function Filters({
  filters,
  languages,
  onChange,
}: {
  filters: ModelFilters;
  languages: string[];
  onChange: (next: ModelFilters) => void;
}) {
  const t = useTranslations("models");
  const locale = useLocale();
  const ids = {
    q: useId(),
    task: useId(),
    language: useId(),
    device: useId(),
    commercial: useId(),
  };

  // Arama kutusu yerel durumda; adres yazdıkça değil, kısa bir duraksamadan sonra güncellenir.
  const [text, setText] = useState(filters.q ?? "");
  const commitSearch = useEffectEvent((q: string | undefined) => {
    if (q !== filters.q) onChange({ ...filters, q });
  });
  useEffect(() => {
    const timer = setTimeout(() => commitSearch(text.trim() || undefined), SEARCH_DEBOUNCE_MS);
    return () => clearTimeout(timer);
  }, [text]);
  // Adres dışarıdan değişirse (filtreleri temizle, geri tuşu) kutu da eşitlenir.
  const [syncedQ, setSyncedQ] = useState(filters.q);
  if (syncedQ !== filters.q) {
    setSyncedQ(filters.q);
    if ((text.trim() || undefined) !== filters.q) setText(filters.q ?? "");
  }

  const set = <K extends keyof ModelFilters>(key: K, value: ModelFilters[K] | "") => {
    const next = { ...filters, [key]: value === "" ? undefined : value };
    if (!next.language) delete next.language_support;
    if (!next.device) delete next.device_status;
    onChange(next);
  };
  // Listede olmayan bir dil adresten geldiyse yine seçenek olarak görünsün.
  const languageOptions =
    filters.language && !languages.includes(filters.language)
      ? [filters.language, ...languages]
      : languages;

  return (
    <section aria-label={t("filters.label")} className="space-y-3">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-[minmax(0,2fr)_repeat(4,minmax(0,1fr))]">
        <div className="space-y-1.5 sm:col-span-2 lg:col-span-1">
          <Label htmlFor={ids.q}>{t("filters.search")}</Label>
          <div className="relative">
            <SearchIcon
              aria-hidden="true"
              className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground"
            />
            <Input
              id={ids.q}
              type="search"
              value={text}
              maxLength={100}
              placeholder={t("filters.searchPlaceholder")}
              onChange={(e) => setText(e.target.value)}
              className="pl-8"
            />
          </div>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={ids.task}>{t("filters.task")}</Label>
          <NativeSelect
            id={ids.task}
            value={filters.task ?? ""}
            onChange={(e) => set("task", e.target.value as ModelFilters["task"] | "")}
          >
            <option value="">{t("filters.any")}</option>
            {TASKS.map((task) => (
              <option key={task} value={task}>
                {t(`task.${task}`)}
              </option>
            ))}
          </NativeSelect>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={ids.language}>{t("filters.language")}</Label>
          <NativeSelect
            id={ids.language}
            value={filters.language ?? ""}
            onChange={(e) => set("language", e.target.value)}
          >
            <option value="">{t("filters.any")}</option>
            {languageOptions.map((code) => (
              <option key={code} value={code}>
                {languageName(code, locale)}
              </option>
            ))}
          </NativeSelect>
          <SwitchField
            label={t("filters.officialOnly")}
            hint={t("filters.languageHint")}
            disabled={!filters.language}
            checked={filters.language_support?.join() === "official"}
            onChange={(on) => set("language_support", on ? ["official"] : "")}
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={ids.device}>{t("filters.device")}</Label>
          <NativeSelect
            id={ids.device}
            value={filters.device ?? ""}
            onChange={(e) => set("device", e.target.value as ModelFilters["device"] | "")}
          >
            <option value="">{t("filters.any")}</option>
            {DEVICES.map((device) => (
              <option key={device} value={device}>
                {device.toUpperCase()}
              </option>
            ))}
          </NativeSelect>
          <SwitchField
            label={t("filters.includeUntested")}
            hint={t("filters.deviceHint")}
            disabled={!filters.device}
            checked={!!filters.device && includesUntested(filters)}
            onChange={(on) => set("device_status", on ? WITH_UNTESTED : "")}
          />
        </div>
        <div className="space-y-1.5">
          <Label htmlFor={ids.commercial}>{t("filters.commercialUse")}</Label>
          <NativeSelect
            id={ids.commercial}
            value={filters.commercial_use ?? ""}
            onChange={(e) =>
              set("commercial_use", e.target.value as ModelFilters["commercial_use"] | "")
            }
          >
            <option value="">{t("filters.any")}</option>
            {COMMERCIAL_USES.map((c) => (
              <option key={c} value={c}>
                {t(`commercialShort.${c}`)}
              </option>
            ))}
          </NativeSelect>
        </div>
      </div>
    </section>
  );
}

function ResultsSkeleton() {
  return (
    <div className="grid gap-3 md:grid-cols-2" aria-hidden="true">
      {[0, 1, 2, 3].map((i) => (
        <Card key={i} className="gap-3 px-5 py-4">
          <Skeleton className="h-5 w-1/2" />
          <Skeleton className="h-3 w-1/3" />
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-5 w-3/4" />
        </Card>
      ))}
    </div>
  );
}

export function ModelExplorerSkeleton() {
  return (
    <div className="space-y-4">
      <Skeleton className="h-16 w-full" />
      <ResultsSkeleton />
    </div>
  );
}

/** Model Kaşifi: filtreler, sonuç kartları ve sağ panelde ayrıntı. */
export function ModelExplorer() {
  const t = useTranslations("models");
  const { filters, selected, setFilters, select } = useExplorerUrl();
  const list = useModels(filters);
  // Dil seçenekleri tüm katalogdan (filtresiz liste, önbellekte paylaşılır).
  const catalog = useModels({});
  const languages = useMemo(() => catalogLanguages(catalog.data ?? []), [catalog.data]);
  const setInspectorOpen = useUiStore((s) => s.setInspectorOpen);
  const active = hasActiveFilters(filters);

  // Adreste seçili model varsa (paylaşılan bağlantı, Kurulu Modeller'den gelen
  // bağlantı) panel açık gelir. Next sayfayı gizleyip geri getirdiğinde de
  // (Activity) efekt yeniden çalışır; bir ref ile "yalnızca ilk kez" denirse
  // geri dönüşte panel kapalı kalır.
  useEffect(() => {
    if (selected) setInspectorOpen(true);
  }, [selected, setInspectorOpen]);

  const onSelect = (key: string) => {
    select(key);
    setInspectorOpen(true);
  };
  const clear = () => setFilters({});

  let body;
  if (list.isPending) {
    body = <ResultsSkeleton />;
  } else if (list.isError) {
    const error = list.error;
    body = (
      <ErrorState
        title={t("error.title")}
        message={error.message}
        requestId={error instanceof ApiError ? error.requestId : undefined}
        onRetry={() => void list.refetch()}
        retrying={list.isFetching}
      />
    );
  } else if (list.data.length === 0) {
    const deviceOnly = !!filters.device && !includesUntested(filters);
    body = !active ? (
      <EmptyState
        icon={CompassIcon}
        title={t("empty.catalogTitle")}
        description={t("empty.catalogNote")}
      />
    ) : deviceOnly ? (
      <EmptyState
        icon={CompassIcon}
        title={t("empty.deviceTitle")}
        description={t("empty.deviceNote")}
        action={
          <div className="flex flex-wrap justify-center gap-2">
            <Button
              variant="outline"
              onClick={() => setFilters({ ...filters, device_status: WITH_UNTESTED })}
            >
              {t("empty.showUntested")}
            </Button>
            <Button variant="ghost" onClick={clear}>
              {t("filters.clear")}
            </Button>
          </div>
        }
      />
    ) : (
      <EmptyState
        icon={CompassIcon}
        title={t("empty.noMatchTitle")}
        description={t("empty.noMatchNote")}
        action={
          <Button variant="outline" onClick={clear}>
            {t("filters.clear")}
          </Button>
        }
      />
    );
  } else {
    body = (
      <ul
        className={cn("grid gap-3 md:grid-cols-2", list.isPlaceholderData && "opacity-60")}
        aria-busy={list.isPlaceholderData}
        aria-label={t("filters.count", { count: list.data.length })}
      >
        {list.data.map((m) => (
          <li key={m.key} className="grid">
            <ModelCard model={m} selected={m.key === selected} onSelect={onSelect} />
          </li>
        ))}
      </ul>
    );
  }

  return (
    <div className="space-y-5">
      <Filters filters={filters} languages={languages} onChange={setFilters} />
      <div className="flex min-h-9 flex-wrap items-center justify-between gap-2">
        <p role="status" className="text-sm text-muted-foreground">
          {list.data ? t("filters.count", { count: list.data.length }) : null}
        </p>
        {active ? (
          <Button variant="ghost" size="sm" onClick={clear}>
            <XIcon aria-hidden="true" />
            {t("filters.clear")}
          </Button>
        ) : null}
      </div>
      {body}
      <InspectorPanel title={t("detail.title")}>
        <ModelDetailPanel modelKey={selected} />
      </InspectorPanel>
    </div>
  );
}
