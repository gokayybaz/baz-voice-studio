"use client";

import {
  CircleCheckIcon,
  CircleDashedIcon,
  CircleXIcon,
  HistoryIcon,
  LockIcon,
  type LucideIcon,
  RefreshCwIcon,
  TriangleAlertIcon,
} from "lucide-react";
import { useFormatter, useLocale, useNow, useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { HubCheck, HubIssue } from "@/lib/api/client";
import { formatBytes } from "@/lib/format/bytes";
import { cn } from "@/lib/utils";

import { useCheckModelHub } from "./queries";

type Variant = "success" | "warning" | "danger" | "neutral";
type State = NonNullable<HubCheck["status"]> | "unchecked" | "stale";

const look: Record<State, { variant: Variant; Icon: LucideIcon }> = {
  verified: { variant: "success", Icon: CircleCheckIcon },
  mismatch: { variant: "danger", Icon: TriangleAlertIcon },
  revision_not_found: { variant: "danger", Icon: CircleXIcon },
  repository_unavailable: { variant: "warning", Icon: CircleXIcon },
  unchecked: { variant: "neutral", Icon: CircleDashedIcon },
  stale: { variant: "warning", Icon: HistoryIcon },
};

/** Sonucun durumu: eski bir sonuç, ne dediğinden bağımsız olarak "eski"dir. */
export function hubState(hub: HubCheck | undefined): State {
  if (!hub?.status) return "unchecked";
  return hub.stale ? "stale" : hub.status;
}

export function HubStatusBadge({ hub }: { hub: HubCheck | undefined }) {
  const t = useTranslations("models.hub.status");
  const state = hubState(hub);
  const { variant, Icon } = look[state];
  return (
    <Badge variant={variant} data-value={state}>
      <Icon aria-hidden="true" />
      {t(state)}
    </Badge>
  );
}

function IssueItem({ issue }: { issue: HubIssue }) {
  const t = useTranslations("models.hub.issues");
  const locale = useLocale();
  const size = (n: number | undefined) =>
    n === undefined ? "?" : formatBytes(n, locale, { binary: false });
  return (
    <li className="space-y-0.5 text-xs">
      <p>
        <span className="font-mono">{issue.path}</span> — {t(issue.kind)}
      </p>
      {issue.kind === "size_mismatch" ? (
        <p className="text-muted-foreground">
          {t("sizes", { catalog: size(issue.catalog_size), hub: size(issue.hub_size) })}
        </p>
      ) : null}
      {issue.kind === "sha256_mismatch" ? (
        <p className="truncate font-mono text-muted-foreground" title={issue.hub_sha256}>
          {t("hubSha", { sha: issue.hub_sha256 ?? "?" })}
        </p>
      ) : null}
    </li>
  );
}

/** Bir sürümün son Hugging Face kontrolü: durum, erişim, sayılar, farklar. */
export function HubSection({ hub }: { hub: HubCheck | undefined }) {
  const t = useTranslations("models.hub");
  const format = useFormatter();
  const now = useNow({ updateInterval: 30_000 });
  const state = hubState(hub);
  const when = (iso: string) => format.relativeTime(new Date(iso), now);

  return (
    <div className="space-y-2 text-sm" data-hub={state}>
      <div className="flex flex-wrap items-center gap-2">
        <HubStatusBadge hub={hub} />
        {hub?.checked_at ? (
          <span className="text-xs text-muted-foreground">
            {t("checkedAt", { when: when(hub.checked_at) })}
          </span>
        ) : null}
      </div>
      <p className="text-xs text-muted-foreground">{t(`help.${state}`)}</p>

      {hub?.last_error ? (
        <p className="text-xs text-warning" role="note">
          {t("lastError", { when: when(hub.last_attempt_at), error: hub.last_error })}
        </p>
      ) : null}

      {hub?.status && hub.issues.length > 0 ? (
        <ul
          className="space-y-1.5 rounded-md border border-destructive/40 p-2"
          aria-label={t("issues.title")}
        >
          {hub.issues.map((i) => (
            <IssueItem key={`${i.path}:${i.kind}`} issue={i} />
          ))}
        </ul>
      ) : null}

      {hub?.status ? (
        <dl className="grid grid-cols-[7.5rem_1fr] gap-x-2 gap-y-1 text-xs">
          {hub.gated ? (
            <>
              <dt className="text-muted-foreground">{t("access")}</dt>
              <dd className={cn(hub.gated !== "none" && "text-warning")}>
                {hub.gated !== "none" ? (
                  <LockIcon aria-hidden="true" className="mr-1 inline size-3" />
                ) : null}
                {t(`gated.${hub.gated}`)}
              </dd>
            </>
          ) : null}
          {hub.license ? (
            <>
              <dt className="text-muted-foreground">{t("license")}</dt>
              <dd>
                <span className="font-mono">{hub.license}</span>
                {hub.license_matches === false ? (
                  <span className="block text-warning">{t("licenseMismatch")}</span>
                ) : null}
              </dd>
            </>
          ) : null}
          {hub.downloads !== undefined ? (
            <>
              <dt className="text-muted-foreground">{t("downloads")}</dt>
              <dd className="font-mono tabular-nums">{format.number(hub.downloads)}</dd>
            </>
          ) : null}
          {hub.likes !== undefined ? (
            <>
              <dt className="text-muted-foreground">{t("likes")}</dt>
              <dd className="font-mono tabular-nums">{format.number(hub.likes)}</dd>
            </>
          ) : null}
          {hub.last_modified ? (
            <>
              <dt className="text-muted-foreground">{t("lastModified")}</dt>
              <dd>{format.dateTime(new Date(hub.last_modified), { dateStyle: "medium" })}</dd>
            </>
          ) : null}
        </dl>
      ) : null}
    </div>
  );
}

/** Karşılaştırmayı başlatan düğme; sonuç ayrıntı önbelleğine yazılır. */
export function HubCheckButton({ modelKey }: { modelKey: string }) {
  const t = useTranslations("models.hub");
  const check = useCheckModelHub(modelKey);
  return (
    <div className="space-y-2">
      <p className="text-xs text-muted-foreground">{t("explain")}</p>
      <Button
        variant="outline"
        size="sm"
        onClick={() => check.mutate()}
        disabled={check.isPending}
        aria-describedby={check.isError ? `hub-error-${modelKey}` : undefined}
      >
        <RefreshCwIcon aria-hidden="true" className={cn(check.isPending && "animate-spin")} />
        {check.isPending ? t("checking") : t("check")}
      </Button>
      {check.isError ? (
        <p id={`hub-error-${modelKey}`} role="alert" className="text-xs text-destructive">
          {t("checkFailed", { error: check.error.message })}
        </p>
      ) : null}
    </div>
  );
}
