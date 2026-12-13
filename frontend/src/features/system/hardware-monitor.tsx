"use client";

import {
  CpuIcon,
  HardDriveIcon,
  MemoryStickIcon,
  MonitorCogIcon,
  ServerIcon,
  SparklesIcon,
} from "lucide-react";
import { useFormatter, useLocale, useTranslations } from "next-intl";
import type { ReactNode } from "react";

import { ErrorState } from "@/components/feedback/error-state";
import { StatusBadge } from "@/components/feedback/status-badge";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Progress } from "@/components/ui/progress";
import { Skeleton } from "@/components/ui/skeleton";
import { useMounted } from "@/hooks/use-mounted";
import {
  ApiError,
  type CheckResult,
  type EngineStatus,
  type Health,
  type Resources,
} from "@/lib/api/client";
import { formatBytes, formatPercent } from "@/lib/format/bytes";
import { formatDuration } from "@/lib/format/duration";
import { cn } from "@/lib/utils";

import { useStreamState } from "./event-stream";
import { useEngineStatus, useSystemHealth, useSystemResources } from "./queries";

/** Ölçülemeyen bir alanın nedeni (Resources.unavailable). */
export function reasonFor(resources: Resources, metric: string): string | undefined {
  return resources.unavailable.find((u) => u.metric === metric)?.reason;
}

export function Section({
  icon: Icon,
  title,
  description,
  aside,
  children,
}: {
  icon: typeof CpuIcon;
  title: string;
  description?: string;
  aside?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Card className="gap-4">
      <CardHeader className="flex flex-row items-start justify-between gap-3">
        <div className="space-y-1">
          <CardTitle className="flex items-center gap-2 text-base">
            <Icon aria-hidden="true" className="size-4 text-muted-foreground" />
            <h2 className="text-base">{title}</h2>
          </CardTitle>
          {description ? <CardDescription>{description}</CardDescription> : null}
        </div>
        {aside}
      </CardHeader>
      <CardContent className="space-y-4">{children}</CardContent>
    </Card>
  );
}

/** Ölçülmüş bir yüzde: değer + çubuk. Değer yoksa sayı uydurulmaz. */
export function Gauge({
  label,
  value,
  reason,
  detail,
}: {
  label: string;
  value: number | null;
  reason?: string;
  detail?: ReactNode;
}) {
  const t = useTranslations("system");
  const locale = useLocale();
  return (
    <div className="space-y-2">
      <div className="flex items-baseline justify-between gap-3">
        <p className="text-xs text-muted-foreground">{label}</p>
        {value === null ? (
          <p className="text-sm text-muted-foreground">{t("unmeasurable")}</p>
        ) : (
          <p className="font-mono text-xl font-medium">
            {formatPercent(value, locale)}
            <span className="ml-0.5 text-sm text-muted-foreground">%</span>
          </p>
        )}
      </div>
      {value === null ? (
        reason ? (
          <p className="text-xs text-muted-foreground">{reason}</p>
        ) : null
      ) : (
        <Progress
          value={value}
          aria-label={label}
          className={cn(
            value >= 90 && "[&>*]:bg-destructive",
            value >= 75 && value < 90 && "[&>*]:bg-warning",
          )}
        />
      )}
      {detail ? <div className="text-xs text-muted-foreground">{detail}</div> : null}
    </div>
  );
}

function ServicesCard({ health }: { health: Health }) {
  const t = useTranslations("system");
  const format = useFormatter();
  const locale = useLocale();
  const knownChecks = ["postgres", "redis", "worker", "engine"] as const;
  const checkName = (name: string) => {
    const known = knownChecks.find((k) => k === name);
    return known ? t(`services.names.${known}`) : name;
  };
  const checkError = (c: CheckResult) =>
    c.error === "zaman aşımı" ? t("services.timeout") : t("services.failed");
  return (
    <Section
      icon={ServerIcon}
      title={t("services.title")}
      description={t("services.description")}
      aside={<StatusBadge status={health.status} label={t(`status.${health.status}`)} />}
    >
      <ul className="divide-y">
        {health.checks.map((c) => (
          <li
            key={c.name}
            className="flex items-center justify-between gap-3 py-2 first:pt-0 last:pb-0"
          >
            <div className="min-w-0">
              <p className="font-medium">
                {checkName(c.name)}
                {c.critical ? (
                  <span className="ml-2 text-xs font-normal text-muted-foreground">
                    {t("services.critical")}
                  </span>
                ) : null}
              </p>
              {c.status === "fail" ? (
                <p className="text-xs text-destructive">{checkError(c)}</p>
              ) : null}
            </div>
            <div className="flex shrink-0 items-center gap-3">
              <span className="font-mono text-xs text-muted-foreground">
                {t("services.latency", {
                  ms: format.number(c.latency_ms, { maximumFractionDigits: 1 }),
                })}
              </span>
              <StatusBadge
                status={c.status === "ok" ? "ok" : c.critical ? "down" : "degraded"}
                label={c.status === "ok" ? t("status.ok") : t("status.down")}
              />
            </div>
          </li>
        ))}
      </ul>
      <p className="font-mono text-xs text-muted-foreground">
        {t("services.version", { version: health.version })} ·{" "}
        {t("services.uptime", { duration: formatDuration(health.uptime_seconds, locale) })}
      </p>
    </Section>
  );
}

function EngineCard({ engine }: { engine: EngineStatus }) {
  const t = useTranslations("system");
  const locale = useLocale();
  const ok = engine.status === "ok";
  return (
    <Section
      icon={SparklesIcon}
      title={t("engine.title")}
      description={t("engine.description")}
      aside={
        <StatusBadge
          status={ok ? "ok" : engine.status === "unreachable" ? "down" : "degraded"}
          label={ok ? t("status.ok") : t("status.down")}
        />
      }
    >
      {!ok ? (
        <p className="text-muted-foreground">{t(`engine.states.${engine.status}`)}</p>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs text-muted-foreground">{t("engine.preferred")}</span>
            {engine.preferred_device ? (
              <Badge variant="info" className="font-mono uppercase">
                {engine.preferred_device}
              </Badge>
            ) : null}
            {engine.version ? (
              <span className="font-mono text-xs text-muted-foreground">
                {t("engine.version", { version: engine.version })}
              </span>
            ) : null}
          </div>
          <ul className="grid gap-2 sm:grid-cols-2">
            {engine.backends.map((b) => (
              <li key={b.name} className="rounded-md border p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-sm uppercase">{b.name}</span>
                  <StatusBadge
                    status={b.available ? "ok" : "unknown"}
                    label={b.available ? t("engine.available") : t("engine.unavailable")}
                  />
                </div>
                {!b.available && b.reason ? (
                  <p className="mt-1 text-xs text-muted-foreground">{b.reason}</p>
                ) : null}
              </li>
            ))}
          </ul>
          {engine.hardware ? (
            <p className="text-xs text-muted-foreground">
              {engine.hardware.cpu_model} · {engine.hardware.os} {engine.hardware.os_version} (
              {engine.hardware.machine}) · {formatBytes(engine.hardware.total_memory_bytes, locale)}
              {engine.hardware.unified_memory ? ` · ${t("engine.unifiedMemory")}` : ""}
            </p>
          ) : null}
        </>
      )}
    </Section>
  );
}

function ResourceCards({ resources }: { resources: Resources }) {
  const t = useTranslations("system");
  const locale = useLocale();
  const { cpu, memory, disk, gpu } = resources;
  const fmt = (n: number) =>
    new Intl.NumberFormat(locale, { maximumFractionDigits: 2, minimumFractionDigits: 2 }).format(n);
  const pressureStatus = { normal: "ok", warning: "degraded", critical: "down" } as const;

  return (
    <>
      <Section icon={CpuIcon} title={t("cpu.title")} description={cpu.model}>
        <Gauge
          label={t("cpu.usage")}
          value={cpu.usage_percent}
          reason={reasonFor(resources, "cpu.usage_percent")}
          detail={
            cpu.physical_cores
              ? t("cpu.cores", { logical: cpu.logical_cores, physical: cpu.physical_cores })
              : t("cpu.coresLogical", { logical: cpu.logical_cores })
          }
        />
        {cpu.load_average ? (
          <div className="space-y-1">
            <p className="text-xs text-muted-foreground">{t("cpu.load")}</p>
            <p className="font-mono">
              {fmt(cpu.load_average.one)} · {fmt(cpu.load_average.five)} ·{" "}
              {fmt(cpu.load_average.fifteen)}
            </p>
          </div>
        ) : null}
      </Section>

      <Section
        icon={MemoryStickIcon}
        title={t("memory.title")}
        description={t("memory.usedOf", {
          used: formatBytes(memory.used_bytes, locale),
          total: formatBytes(memory.total_bytes, locale),
        })}
        aside={
          memory.pressure ? (
            <StatusBadge
              status={pressureStatus[memory.pressure]}
              label={`${t("memory.pressure")}: ${t(`memory.pressureLevels.${memory.pressure}`)}`}
            />
          ) : null
        }
      >
        <Gauge
          label={t("memory.used")}
          value={memory.used_percent}
          detail={
            <>
              <p>
                {t("memory.available", { available: formatBytes(memory.available_bytes, locale) })}
              </p>
              <p>
                {t("memory.swap", {
                  used: formatBytes(memory.swap_used_bytes, locale),
                  total: formatBytes(memory.swap_total_bytes, locale),
                })}
              </p>
              {!memory.pressure && reasonFor(resources, "memory.pressure") ? (
                <p>
                  {t("memory.pressure")}: {reasonFor(resources, "memory.pressure")}
                </p>
              ) : null}
            </>
          }
        />
      </Section>

      <Section icon={HardDriveIcon} title={t("disk.title")}>
        {disk ? (
          <Gauge
            label={t("disk.used")}
            value={disk.used_percent}
            detail={t("disk.free", {
              free: formatBytes(disk.free_bytes, locale, { binary: false }),
              total: formatBytes(disk.total_bytes, locale, { binary: false }),
            })}
          />
        ) : (
          <Gauge label={t("disk.used")} value={null} reason={reasonFor(resources, "disk")} />
        )}
      </Section>

      <Section icon={MonitorCogIcon} title={t("gpu.title")}>
        <Gauge
          label={t("gpu.usage")}
          value={gpu.usage_percent}
          reason={reasonFor(resources, "gpu.usage_percent")}
        />
      </Section>
    </>
  );
}

export function LiveIndicator({ measuredAt }: { measuredAt?: string }) {
  const t = useTranslations("system");
  const format = useFormatter();
  const state = useStreamState();
  return (
    <div
      className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground"
      aria-live="off"
    >
      <StatusBadge
        status={state === "open" ? "ok" : state === "connecting" ? "unknown" : "degraded"}
        label={t(`live.${state}`)}
      />
      {measuredAt ? (
        <span className="font-mono">
          {t("lastMeasured", {
            time: format.dateTime(new Date(measuredAt), {
              hour: "2-digit",
              minute: "2-digit",
              second: "2-digit",
            }),
          })}
        </span>
      ) : null}
    </div>
  );
}

export function CardSkeleton() {
  return (
    <Card>
      <CardContent className="space-y-3">
        <Skeleton className="h-5 w-1/3" />
        <Skeleton className="h-8 w-1/2" />
        <Skeleton className="h-2 w-full" />
      </CardContent>
    </Card>
  );
}

/** Donanım İzleme: yalnızca ölçülen değerler; ölçülemeyenler nedeniyle belirtilir. */
export function HardwareMonitor() {
  // Sayfa içeriği kabuktan sonra hidrasyona girer; o arada kenar çubuğu sorguları
  // önbelleği doldurmuş olabilir. Veri bağımlı arayüz bağlandıktan sonra çizilir
  // (sunucu HTML'i ile uyuşmazlık olmaz).
  const mounted = useMounted();
  const t = useTranslations("system");
  const stream = useStreamState();
  const health = useSystemHealth();
  const resources = useSystemResources({ live: stream === "open" });
  const engine = useEngineStatus();

  if (!mounted) {
    return (
      <div className="grid gap-4 lg:grid-cols-2">
        {Array.from({ length: 6 }, (_, i) => (
          <CardSkeleton key={i} />
        ))}
      </div>
    );
  }

  if (health.error instanceof ApiError && health.error.code === "NETWORK_ERROR") {
    return (
      <ErrorState
        title={t("error.title")}
        message={health.error.message}
        onRetry={() => {
          void health.refetch();
          void resources.refetch();
          void engine.refetch();
        }}
        retrying={health.isFetching}
      />
    );
  }

  return (
    <div className="space-y-4">
      <LiveIndicator measuredAt={resources.data?.measured_at} />
      <div className="grid gap-4 lg:grid-cols-2">
        {resources.data ? (
          <ResourceCards resources={resources.data} />
        ) : resources.error instanceof ApiError &&
          resources.error.code === "SERVICE_UNAVAILABLE" ? (
          <p className="text-muted-foreground lg:col-span-2">{t("measuring")}</p>
        ) : (
          <>
            <CardSkeleton />
            <CardSkeleton />
            <CardSkeleton />
            <CardSkeleton />
          </>
        )}
        {health.data ? <ServicesCard health={health.data} /> : <CardSkeleton />}
        {engine.data ? <EngineCard engine={engine.data} /> : <CardSkeleton />}
      </div>
    </div>
  );
}
