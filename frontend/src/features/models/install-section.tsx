"use client";

import {
  CircleAlertIcon,
  CircleCheckIcon,
  CircleDashedIcon,
  CircleXIcon,
  LoaderCircleIcon,
  PackageCheckIcon,
  PackagePlusIcon,
  RotateCwIcon,
  Trash2Icon,
} from "lucide-react";
import { useFormatter, useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type {
  InstallationPhase,
  ModelDetail,
  ModelInstallation,
  ModelVersionDetail,
} from "@/lib/api/client";
import { cn } from "@/lib/utils";

import { ConfirmButton, MutationError } from "./download-section";
import { useRemoveInstall, useRetryInstall, useStartInstall } from "./queries";

const PHASES: InstallationPhase[] = ["environment", "smoke", "finalize"];

const DEVICE_ORDER = ["mps", "cuda"];
const deviceRank = (name: string) => {
  const i = DEVICE_ORDER.indexOf(name);
  return i < 0 ? DEVICE_ORDER.length : i;
};

const CHECKS = ["imports", "config", "weights", "files"] as const;
const isKnownCheck = (name: string): name is (typeof CHECKS)[number] =>
  (CHECKS as readonly string[]).includes(name);

export const installStatusVariant = {
  pending: "neutral",
  installing: "info",
  installed: "success",
  failed: "danger",
  removing: "neutral",
} as const;

export function InstallStatusBadge({ installation }: { installation: ModelInstallation }) {
  const t = useTranslations("models.install");
  const s = installation.status;
  return (
    <Badge variant={installStatusVariant[s]} data-value={s}>
      {s === "installed" ? <PackageCheckIcon aria-hidden="true" /> : null}
      {s === "failed" ? <CircleAlertIcon aria-hidden="true" /> : null}
      {t(`status.${s}`)}
    </Badge>
  );
}

/** Kurulum adımları; süren adım `aria-current="step"` ile işaretlenir. */
function PhaseSteps({ phase }: { phase: InstallationPhase | undefined }) {
  const t = useTranslations("models.install");
  const current = phase ? PHASES.indexOf(phase) : -1;
  return (
    <ol className="space-y-1 text-xs" aria-label={t("stepsLabel")}>
      {PHASES.map((p, i) => {
        const state = i < current ? "done" : i === current ? "current" : "todo";
        return (
          <li
            key={p}
            data-step={p}
            data-state={state}
            aria-current={state === "current" ? "step" : undefined}
            className={cn(
              "flex items-center gap-1.5",
              state === "todo" && "text-muted-foreground",
              state === "current" && "font-medium",
            )}
          >
            {state === "done" ? (
              <CircleCheckIcon aria-hidden="true" className="size-3.5 text-success" />
            ) : state === "current" ? (
              <LoaderCircleIcon
                aria-hidden="true"
                className="size-3.5 animate-spin text-highlight"
              />
            ) : (
              <CircleDashedIcon aria-hidden="true" className="size-3.5" />
            )}
            {t(`phase.${p}`)}
            <span className="sr-only"> · {t(`stepState.${state}`)}</span>
          </li>
        );
      })}
    </ol>
  );
}

/** Duman testi kontrolleri; ayrıntı yalnızca başarısız kontrolde gösterilir. */
function SmokeChecks({ installation }: { installation: ModelInstallation }) {
  const t = useTranslations("models.install");
  const smoke = installation.smoke_test;
  if (!smoke) return null;
  return (
    <ul className="space-y-1 text-xs" aria-label={t("smokeLabel")} data-smoke={smoke.ok}>
      {smoke.checks.map((c) => (
        <li key={c.name} className="flex gap-1.5">
          {c.ok ? (
            <CircleCheckIcon aria-hidden="true" className="mt-px size-3.5 shrink-0 text-success" />
          ) : (
            <CircleXIcon aria-hidden="true" className="mt-px size-3.5 shrink-0 text-destructive" />
          )}
          <span>
            {isKnownCheck(c.name) ? t(`check.${c.name}`) : c.name}
            <span className="sr-only"> · {c.ok ? t("checkOk") : t("checkFailed")}</span>
            {c.ok ? null : <span className="block text-destructive">{c.detail}</span>}
          </span>
        </li>
      ))}
    </ul>
  );
}

/** Ortam özeti: Python, runtime, ana paketler ve görünen hızlandırıcılar. */
export function EnvironmentSummary({ installation }: { installation: ModelInstallation }) {
  const t = useTranslations("models.install");
  const smoke = installation.smoke_test;
  // jsonb anahtarları sıralı saklar; bu Mac uygulamasında MPS önce gelir.
  const devices = Object.entries(smoke?.devices ?? {}).sort(
    ([a], [b]) => deviceRank(a) - deviceRank(b) || a.localeCompare(b),
  );
  const main = Object.entries(smoke?.packages ?? {});
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
      <dt className="text-muted-foreground">{t("runtime")}</dt>
      <dd className="font-mono">{installation.runtime}</dd>
      {installation.python_version ? (
        <>
          <dt className="text-muted-foreground">{t("python")}</dt>
          <dd className="font-mono">{installation.python_version}</dd>
        </>
      ) : null}
      {main.length > 0 ? (
        <>
          <dt className="text-muted-foreground">{t("packages")}</dt>
          <dd className="font-mono">
            {main.map(([name, version]) => `${name} ${version}`).join(" · ")}
            {installation.packages ? (
              <span className="font-sans text-muted-foreground">
                {" "}
                {t("packageCount", { count: installation.packages.length })}
              </span>
            ) : null}
          </dd>
        </>
      ) : null}
      {devices.length > 0 ? (
        <>
          <dt className="text-muted-foreground">{t("accelerators")}</dt>
          <dd>
            {devices
              .map(([name, ok]) => `${name.toUpperCase()}: ${ok ? t("available") : t("absent")}`)
              .join(" · ")}
          </dd>
        </>
      ) : null}
    </dl>
  );
}

function StartInstall({ model, version }: { model: ModelDetail; version: ModelVersionDetail }) {
  const t = useTranslations("models.install");
  const start = useStartInstall(model.key, version.version);
  return (
    <div className="space-y-2">
      <p className="text-xs text-muted-foreground">{t("explain")}</p>
      <Button size="sm" onClick={() => start.mutate()} disabled={start.isPending}>
        <PackagePlusIcon aria-hidden="true" />
        {t("start")}
      </Button>
      <MutationError error={start.error} />
    </div>
  );
}

function InstallationView({ installation }: { installation: ModelInstallation }) {
  const t = useTranslations("models.install");
  const format = useFormatter();
  const retry = useRetryInstall(installation);
  const remove = useRemoveInstall(installation);
  const busy = retry.isPending || remove.isPending;
  const s = installation.status;
  return (
    <div className="space-y-2" data-installation={s}>
      <div className="flex flex-wrap items-center gap-2">
        <InstallStatusBadge installation={installation} />
        {s === "installed" && installation.installed_at ? (
          <span className="text-xs text-muted-foreground">
            {format.dateTime(new Date(installation.installed_at), {
              dateStyle: "medium",
              timeStyle: "short",
            })}
          </span>
        ) : null}
      </div>
      <p className="text-xs text-muted-foreground">{t(`help.${s}`)}</p>

      {s === "installing" || s === "pending" ? <PhaseSteps phase={installation.phase} /> : null}
      {s === "installed" || s === "failed" ? (
        <EnvironmentSummary installation={installation} />
      ) : null}
      {s === "installed" || s === "failed" ? <SmokeChecks installation={installation} /> : null}
      {installation.error ? (
        <p className="text-xs break-words text-destructive" role="note">
          {installation.error}
        </p>
      ) : null}

      {s === "installed" || s === "failed" ? (
        <div className="flex flex-wrap gap-2">
          {s === "failed" ? (
            <Button size="sm" onClick={() => retry.mutate()} disabled={busy}>
              <RotateCwIcon aria-hidden="true" />
              {t("retry")}
            </Button>
          ) : null}
          <ConfirmButton
            label={t("remove")}
            title={t("removeTitle")}
            description={t(s === "installed" ? "removeDescription" : "removeFailedDescription")}
            confirm={t("removeConfirm")}
            icon={<Trash2Icon aria-hidden="true" />}
            onConfirm={() => remove.mutate()}
            disabled={busy}
          />
        </div>
      ) : null}
      <MutationError error={retry.error ?? remove.error} />
    </div>
  );
}

/** Kurulumu varsa durumu; yoksa doğrulanmış indirmeden kurma düğmesi. */
export function InstallSection({
  model,
  version,
}: {
  model: ModelDetail;
  version: ModelVersionDetail;
}) {
  if (version.installation)
    return <InstallationView key={version.installation.id} installation={version.installation} />;
  return <StartInstall model={model} version={version} />;
}

/** Kurulum bloğu gösterilir mi: kurulum var ya da indirme doğrulandı. */
export function showInstall(version: ModelVersionDetail): boolean {
  if (version.installation) return true;
  const d = version.download;
  return !!d && d.status === "completed" && !!d.verified_at && version.catalog_status === "active";
}
