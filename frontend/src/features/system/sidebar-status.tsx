"use client";

import { useLocale, useTranslations } from "next-intl";

import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useMounted } from "@/hooks/use-mounted";
import { Link } from "@/i18n/navigation";
import { ApiError } from "@/lib/api/client";
import { formatPercent } from "@/lib/format/bytes";
import { cn } from "@/lib/utils";

import { useStreamState } from "./event-stream";
import { useEngineStatus, useSystemHealth, useSystemResources } from "./queries";

const dotColor = {
  ok: "bg-success",
  degraded: "bg-warning",
  down: "bg-destructive",
  unknown: "bg-muted-foreground",
} as const;

/**
 * Kenar çubuğunun altındaki durum alanı: sistem durumu, engine'in tercih ettiği
 * cihaz ve bellek kullanımı. Yalnızca ölçülen değerler gösterilir.
 */
export function SidebarStatus({ collapsed = false }: { collapsed?: boolean }) {
  const mounted = useMounted(); // bkz. HardwareMonitor: önbellek hidrasyondan önce dolabilir
  const t = useTranslations("system");
  const locale = useLocale();
  const stream = useStreamState();
  const health = useSystemHealth();
  const engine = useEngineStatus();
  const resources = useSystemResources({ live: stream === "open" });

  if (!mounted) {
    return <div aria-hidden="true" className={cn("h-9 rounded-md", collapsed && "h-8")} />;
  }

  const apiDown = health.error instanceof ApiError && health.error.code === "NETWORK_ERROR";
  const status = apiDown ? "down" : (health.data?.status ?? "unknown");
  const statusLabel = apiDown
    ? t("status.apiUnreachable")
    : t(`status.${health.data?.status ?? "unknown"}`);
  // API'ye ulaşılamıyorsa önbellekteki son değerler güncel değildir: gösterilmez.
  const device = !apiDown && engine.data?.status === "ok" ? engine.data.preferred_device : null;
  const memory = apiDown ? undefined : resources.data?.memory.used_percent;

  const details = [
    device ? device.toUpperCase() : null,
    memory !== undefined ? t("sidebar.memory", { percent: formatPercent(memory, locale) }) : null,
  ].filter(Boolean);

  const link = (
    <Link
      href="/system/hardware"
      aria-label={`${t("sidebar.label")}: ${statusLabel}${details.length ? ` · ${details.join(" · ")}` : ""}`}
      className={cn(
        "flex items-center gap-2 rounded-md px-2 py-1.5 text-xs hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-sidebar-ring focus-visible:outline-none",
        collapsed && "justify-center px-0",
      )}
    >
      <span
        aria-hidden="true"
        data-status={status}
        className={cn("size-2 shrink-0 rounded-full", dotColor[status])}
      />
      {collapsed ? null : (
        <span className="min-w-0 flex-1">
          <span className="block truncate font-medium text-sidebar-foreground">{statusLabel}</span>
          {details.length ? (
            <span className="block truncate font-mono text-muted-foreground">
              {details.join(" · ")}
            </span>
          ) : null}
        </span>
      )}
    </Link>
  );

  if (!collapsed) return link;
  return (
    <Tooltip>
      <TooltipTrigger asChild>{link}</TooltipTrigger>
      <TooltipContent side="right">
        {statusLabel}
        {details.length ? ` · ${details.join(" · ")}` : ""}
      </TooltipContent>
    </Tooltip>
  );
}
