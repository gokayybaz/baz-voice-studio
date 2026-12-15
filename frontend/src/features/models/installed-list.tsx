"use client";

import { BoxesIcon, CompassIcon } from "lucide-react";
import { useFormatter, useTranslations } from "next-intl";

import { EmptyState } from "@/components/feedback/empty-state";
import { ErrorState } from "@/components/feedback/error-state";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Link } from "@/i18n/navigation";
import { ApiError, type ModelInstallation } from "@/lib/api/client";

import { EnvironmentSummary, InstallStatusBadge } from "./install-section";
import { useInstallations } from "./queries";

function InstallationRow({ installation }: { installation: ModelInstallation }) {
  const t = useTranslations("models.installed");
  const ti = useTranslations("models.install");
  const format = useFormatter();
  const date = installation.installed_at ?? installation.updated_at;
  return (
    <li
      className="space-y-3 rounded-lg border bg-card p-4"
      data-installation-id={installation.id}
      data-installation={installation.status}
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0 space-y-0.5">
          <h2 className="font-semibold">
            {installation.model_name}{" "}
            <span className="font-mono text-sm font-normal text-muted-foreground">
              {installation.version}
            </span>
          </h2>
          <p className="text-xs text-muted-foreground">
            {format.dateTime(new Date(date), { dateStyle: "medium", timeStyle: "short" })}
          </p>
        </div>
        <div className="flex items-center gap-2">
          <InstallStatusBadge installation={installation} />
          <Button variant="outline" size="sm" asChild>
            <Link href={`/models/explore?model=${encodeURIComponent(installation.model_key)}`}>
              {t("open")}
            </Link>
          </Button>
        </div>
      </div>
      {installation.status === "installing" && installation.phase ? (
        <p className="text-xs">{ti(`phase.${installation.phase}`)}</p>
      ) : null}
      {installation.status === "installed" || installation.status === "failed" ? (
        <EnvironmentSummary installation={installation} />
      ) : null}
      {installation.error ? (
        <p className="text-xs break-words text-destructive" role="note">
          {installation.error}
        </p>
      ) : null}
    </li>
  );
}

/** Kurulu Modeller: bütün kurulumlar, canlı durumlarıyla (SSE). */
export function InstalledList() {
  const t = useTranslations("models.installed");
  const list = useInstallations();
  if (list.isPending) {
    return (
      <div className="space-y-3" aria-busy="true">
        {[0, 1].map((i) => (
          <Skeleton key={i} className="h-28 w-full" />
        ))}
      </div>
    );
  }
  if (list.isError) {
    return (
      <ErrorState
        title={t("errorTitle")}
        message={list.error.message}
        requestId={list.error instanceof ApiError ? list.error.requestId : undefined}
        onRetry={() => void list.refetch()}
        retrying={list.isFetching}
      />
    );
  }
  if (list.data.length === 0) {
    return (
      <EmptyState
        icon={BoxesIcon}
        title={t("empty")}
        description={t("emptyDescription")}
        action={
          <Button size="sm" asChild>
            <Link href="/models/explore">
              <CompassIcon aria-hidden="true" />
              {t("explore")}
            </Link>
          </Button>
        }
      />
    );
  }
  return (
    <ul className="space-y-3" aria-label={t("listLabel")}>
      {list.data.map((i) => (
        <InstallationRow key={i.id} installation={i} />
      ))}
    </ul>
  );
}
