"use client";

import {
  ActivityIcon,
  ArrowRightIcon,
  BoxesIcon,
  GaugeIcon,
  HistoryIcon,
  LibraryIcon,
  ServerIcon,
  SparklesIcon,
  ZapIcon,
} from "lucide-react";
import { useFormatter, useNow, useTranslations } from "next-intl";

import { ErrorState } from "@/components/feedback/error-state";
import { StatusBadge } from "@/components/feedback/status-badge";
import { isPageReady, navItems, pages } from "@/components/layout/nav";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import {
  CardSkeleton,
  Gauge,
  LiveIndicator,
  reasonFor,
  Section,
} from "@/features/system/hardware-monitor";
import { useStreamState } from "@/features/system/event-stream";
import {
  useEngineStatus,
  useSystemActivity,
  useSystemHealth,
  useSystemResources,
} from "@/features/system/queries";
import { useMounted } from "@/hooks/use-mounted";
import { Link } from "@/i18n/navigation";
import { type ActivityEvent, ApiError } from "@/lib/api/client";

const knownChecks = ["postgres", "redis", "worker", "engine"] as const;

const isNetworkError = (e: unknown) => e instanceof ApiError && e.code === "NETWORK_ERROR";

function StatusSection() {
  const t = useTranslations();
  const health = useSystemHealth();
  const engine = useEngineStatus();
  const apiDown = isNetworkError(health.error);
  const checkName = (name: string) => {
    const known = knownChecks.find((k) => k === name);
    return known ? t(`system.services.names.${known}`) : name;
  };

  const engineOk = !apiDown && engine.data?.status === "ok";
  const engineStatus = apiDown
    ? "down"
    : !engine.data
      ? "unknown"
      : engineOk
        ? "ok"
        : engine.data.status === "unreachable"
          ? "down"
          : "degraded";

  return (
    <Section
      icon={ServerIcon}
      title={t("overview.status.title")}
      aside={
        <Button asChild variant="ghost" size="sm">
          <Link href="/system/hardware">
            {t("overview.status.details")}
            <ArrowRightIcon aria-hidden="true" />
          </Link>
        </Button>
      }
    >
      <dl className="grid gap-4 sm:grid-cols-2">
        <div className="space-y-1.5">
          <dt className="text-xs text-muted-foreground">API</dt>
          <dd>
            {apiDown ? (
              <StatusBadge status="down" label={t("system.status.apiUnreachable")} />
            ) : health.data ? (
              <StatusBadge
                status={health.data.status}
                label={t(`system.status.${health.data.status}`)}
              />
            ) : (
              <Skeleton className="h-5 w-24" />
            )}
          </dd>
        </div>
        <div className="space-y-1.5">
          <dt className="text-xs text-muted-foreground">{t("overview.status.engine")}</dt>
          <dd className="flex flex-wrap items-center gap-2">
            <StatusBadge
              status={engineStatus}
              label={engineOk ? t("system.status.ok") : t(`system.status.${engineStatus}`)}
            />
            {engineOk && engine.data?.preferred_device ? (
              <Badge variant="info" className="font-mono uppercase">
                {engine.data.preferred_device}
              </Badge>
            ) : null}
          </dd>
          {!apiDown && engine.data && !engineOk ? (
            <dd className="text-xs text-muted-foreground">
              {t(`system.engine.states.${engine.data.status}`)}
            </dd>
          ) : null}
        </div>
      </dl>
      {!apiDown && health.data ? (
        <ul className="divide-y border-t pt-1" aria-label={t("system.services.title")}>
          {health.data.checks.map((c) => (
            <li key={c.name} className="flex items-center justify-between gap-3 py-2 last:pb-0">
              <span>{checkName(c.name)}</span>
              <StatusBadge
                status={c.status === "ok" ? "ok" : c.critical ? "down" : "degraded"}
                label={c.status === "ok" ? t("system.status.ok") : t("system.status.down")}
              />
            </li>
          ))}
        </ul>
      ) : null}
    </Section>
  );
}

function ResourcesSection() {
  const t = useTranslations();
  const stream = useStreamState();
  const health = useSystemHealth();
  const resources = useSystemResources({ live: stream === "open" });
  const r = isNetworkError(health.error) ? undefined : resources.data;

  return (
    <Section
      icon={GaugeIcon}
      title={t("overview.resources.title")}
      description={t("overview.resources.description")}
      aside={
        <Button asChild variant="ghost" size="sm">
          <Link href="/system/hardware">
            {t("overview.resources.open")}
            <ArrowRightIcon aria-hidden="true" />
          </Link>
        </Button>
      }
    >
      {r ? (
        <>
          <div className="grid gap-5 sm:grid-cols-2">
            <Gauge
              label={t("overview.resources.cpu")}
              value={r.cpu.usage_percent}
              reason={reasonFor(r, "cpu.usage_percent")}
            />
            <Gauge label={t("overview.resources.memory")} value={r.memory.used_percent} />
            <Gauge
              label={t("overview.resources.disk")}
              value={r.disk?.used_percent ?? null}
              reason={reasonFor(r, "disk")}
            />
            <Gauge
              label={t("overview.resources.gpu")}
              value={r.gpu.usage_percent}
              reason={reasonFor(r, "gpu.usage_percent")}
            />
          </div>
          <LiveIndicator measuredAt={r.measured_at} />
        </>
      ) : isNetworkError(health.error) ? (
        <p className="text-muted-foreground">{t("system.status.apiUnreachable")}</p>
      ) : (
        <div className="grid gap-5 sm:grid-cols-2">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-12" />
          ))}
        </div>
      )}
    </Section>
  );
}

const libraryItems = [
  { key: "voices", page: "voices", icon: LibraryIcon },
  { key: "generations", page: "history", icon: HistoryIcon },
  { key: "models", page: "modelsInstalled", icon: BoxesIcon },
] as const;

/** Sayı yok: bu veriler henüz yok, "0" yazmak ölçülmemiş bir değer olur. */
function LibrarySection() {
  const t = useTranslations();
  return (
    <Section
      icon={SparklesIcon}
      title={t("overview.library.title")}
      description={t("overview.library.description")}
    >
      <ul className="grid gap-3 sm:grid-cols-3">
        {libraryItems.map(({ key, page, icon: Icon }) => (
          <li key={key} className="flex flex-col gap-2 rounded-md border border-dashed p-4">
            <Icon aria-hidden="true" className="size-4 text-muted-foreground" />
            <p className="font-medium">{t(`overview.library.items.${key}`)}</p>
            <p className="text-xs text-muted-foreground">
              {t("overview.library.comingIn", {
                phase: String(pages[page].phase).padStart(2, "0"),
              })}
            </p>
          </li>
        ))}
      </ul>
    </Section>
  );
}

const levelStatus = { DEBUG: "unknown", INFO: "ok", WARN: "degraded", ERROR: "down" } as const;
const knownCodes = ["api.started", "api.stopped", "registry.synced"] as const;

function ActivityItem({ event }: { event: ActivityEvent }) {
  const t = useTranslations("overview.activity");
  const format = useFormatter();
  const now = useNow({ updateInterval: 30_000 }); // "2 dakika önce" kendiliğinden ilerler
  const code = knownCodes.find((c) => c === event.code);
  const created = new Date(event.created_at);
  return (
    <li className="flex items-center justify-between gap-3 py-2 first:pt-0 last:pb-0">
      <div className="min-w-0">
        <p className="truncate font-medium">{code ? t(`codes.${code}`) : event.message}</p>
        <p className="font-mono text-xs text-muted-foreground">
          {event.source} · {event.code}
        </p>
      </div>
      <div className="flex shrink-0 flex-col items-end gap-1">
        <StatusBadge status={levelStatus[event.level]} label={t(`levels.${event.level}`)} />
        <time
          dateTime={event.created_at}
          className="text-xs text-muted-foreground"
          title={format.dateTime(created, { dateStyle: "medium", timeStyle: "medium" })}
        >
          {format.relativeTime(created, now)}
        </time>
      </div>
    </li>
  );
}

function ActivitySection() {
  const t = useTranslations("overview.activity");
  const activity = useSystemActivity();
  return (
    <Section icon={ActivityIcon} title={t("title")} description={t("description")}>
      {activity.data ? (
        activity.data.length ? (
          <ul className="divide-y">
            {activity.data.map((e) => (
              <ActivityItem key={e.id} event={e} />
            ))}
          </ul>
        ) : (
          <div className="space-y-1">
            <p>{t("empty")}</p>
            <p className="text-xs text-muted-foreground">{t("emptyHint")}</p>
          </div>
        )
      ) : activity.error ? (
        <ErrorState
          title={t("error")}
          message={activity.error.message}
          onRetry={() => void activity.refetch()}
          retrying={activity.isFetching}
        />
      ) : (
        <div className="space-y-3">
          {Array.from({ length: 3 }, (_, i) => (
            <Skeleton key={i} className="h-9" />
          ))}
        </div>
      )}
    </Section>
  );
}

/** Hedefler sayfa kaydından: yalnızca çalışan sayfalar (isPageReady). */
function QuickActionsSection() {
  const t = useTranslations();
  const actions = navItems.filter((item) => item.key !== "overview" && isPageReady(item.key));
  return (
    <Section
      icon={ZapIcon}
      title={t("overview.quickActions.title")}
      description={t("overview.quickActions.description")}
    >
      <ul className="flex flex-wrap gap-2">
        {actions.map(({ key, href, icon: Icon }) => (
          <li key={key}>
            <Button asChild variant="outline">
              <Link href={href}>
                <Icon aria-hidden="true" />
                {t(`pages.${key}.title`)}
              </Link>
            </Button>
          </li>
        ))}
      </ul>
    </Section>
  );
}

/** Genel Bakış panosu: yalnızca ölçülen ya da kaydedilen veriler. */
export function OverviewDashboard() {
  const t = useTranslations();
  // Bkz. HardwareMonitor: sorgu önbelleği hidrasyondan önce dolabilir.
  const mounted = useMounted();

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6 px-6 py-8">
      <header className="flex flex-col gap-2">
        <p className="w-fit rounded-md border px-2 py-0.5 font-mono text-xs text-muted-foreground">
          {t("overview.phaseBadge")}
        </p>
        <h1 className="text-3xl">{t("app.name")}</h1>
        <p className="text-muted-foreground">{t("overview.tagline")}</p>
      </header>

      {mounted ? (
        <div className="grid gap-4 lg:grid-cols-2">
          <StatusSection />
          <ResourcesSection />
          <ActivitySection />
          <div className="flex flex-col gap-4">
            <QuickActionsSection />
            <LibrarySection />
          </div>
        </div>
      ) : (
        <div className="grid gap-4 lg:grid-cols-2">
          {Array.from({ length: 4 }, (_, i) => (
            <CardSkeleton key={i} />
          ))}
        </div>
      )}
    </div>
  );
}
