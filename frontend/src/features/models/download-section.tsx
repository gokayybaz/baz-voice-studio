"use client";

import {
  CircleAlertIcon,
  CircleCheckIcon,
  DownloadIcon,
  PauseIcon,
  PlayIcon,
  RotateCwIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react";
import { useFormatter, useLocale, useTranslations } from "next-intl";
import { type ReactNode, useState } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Progress } from "@/components/ui/progress";
import type { ModelDownload, ModelVersionDetail } from "@/lib/api/client";
import { formatBytes } from "@/lib/format/bytes";
import { formatDuration } from "@/lib/format/duration";

import { useChangeDownload, useDeleteDownload, useStartDownload } from "./queries";

function useBytes() {
  const locale = useLocale();
  return (n: number) => formatBytes(n, locale, { binary: false });
}

function MutationError({ error }: { error: Error | null }) {
  const t = useTranslations("models.download");
  if (!error) return null;
  return (
    <p role="alert" className="text-xs text-destructive">
      {t("actionFailed", { error: error.message })}
    </p>
  );
}

/** Geri alınamayan işlem (iptal, silme) için onay penceresi. */
function ConfirmButton({
  label,
  title,
  description,
  confirm,
  icon,
  onConfirm,
  disabled,
}: {
  label: string;
  title: string;
  description: string;
  confirm: string;
  icon: ReactNode;
  onConfirm: () => void;
  disabled?: boolean;
}) {
  const t = useTranslations("models.download");
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="outline" size="sm" onClick={() => setOpen(true)} disabled={disabled}>
        {icon}
        {label}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent closeLabel={t("close")}>
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <DialogClose asChild>
              <Button variant="outline">{t("keep")}</Button>
            </DialogClose>
            <Button
              variant="destructive"
              onClick={() => {
                setOpen(false);
                onConfirm();
              }}
            >
              {confirm}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

function StartDownload({ modelKey, version }: { modelKey: string; version: ModelVersionDetail }) {
  const t = useTranslations("models.download");
  const bytes = useBytes();
  const start = useStartDownload(modelKey, version.version);
  return (
    <div className="space-y-2">
      <p className="text-xs text-muted-foreground">{t("explain")}</p>
      <Button size="sm" onClick={() => start.mutate()} disabled={start.isPending}>
        <DownloadIcon aria-hidden="true" />
        {t("start", { size: bytes(version.download_size_bytes) })}
      </Button>
      <MutationError error={start.error} />
    </div>
  );
}

function ProgressView({ download }: { download: ModelDownload }) {
  const t = useTranslations("models.download");
  const format = useFormatter();
  const locale = useLocale();
  const bytes = useBytes();
  const percent = (download.bytes_done / download.bytes_total) * 100;
  const speed = download.status === "downloading" ? download.speed_bps : undefined;
  const remaining =
    speed && speed > 0 ? (download.bytes_total - download.bytes_done) / speed : undefined;
  return (
    <div className="space-y-1.5">
      <Progress
        value={Math.round(percent)}
        aria-label={t("progressLabel")}
        aria-valuetext={t("progressText", {
          percent: format.number(percent / 100, { style: "percent" }),
        })}
      />
      <p className="flex flex-wrap justify-between gap-x-3 text-xs text-muted-foreground tabular-nums">
        <span>
          {t("bytes", { done: bytes(download.bytes_done), total: bytes(download.bytes_total) })} ·{" "}
          {format.number(percent / 100, { style: "percent", maximumFractionDigits: 1 })}
        </span>
        {speed !== undefined ? (
          <span>
            {t("speed", { speed: bytes(speed) })}
            {remaining !== undefined
              ? ` · ${t("remaining", { time: formatDuration(remaining, locale) })}`
              : null}
          </span>
        ) : null}
      </p>
      {download.status === "downloading" && download.current_file ? (
        <p className="truncate text-xs text-muted-foreground">
          {t("currentFile")} <span className="font-mono">{download.current_file}</span>
        </p>
      ) : null}
    </div>
  );
}

const statusVariant = {
  pending: "neutral",
  downloading: "info",
  paused: "warning",
  completed: "success",
  failed: "danger",
  cancelled: "neutral",
} as const;

function ActiveDownload({ download }: { download: ModelDownload }) {
  const t = useTranslations("models.download");
  const format = useFormatter();
  const change = useChangeDownload(download);
  const remove = useDeleteDownload(download);
  const busy = change.isPending || remove.isPending;
  const s = download.status;

  return (
    <div className="space-y-2" data-download={s}>
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant={statusVariant[s]} data-value={s}>
          {s === "completed" ? <CircleCheckIcon aria-hidden="true" /> : null}
          {s === "failed" ? <CircleAlertIcon aria-hidden="true" /> : null}
          {t(`status.${s}`)}
        </Badge>
        {s === "completed" && download.finished_at ? (
          <span className="text-xs text-muted-foreground">
            {format.dateTime(new Date(download.finished_at), {
              dateStyle: "medium",
              timeStyle: "short",
            })}
          </span>
        ) : null}
      </div>
      <p className="text-xs text-muted-foreground">{t(`help.${s}`)}</p>

      {s !== "completed" ? <ProgressView download={download} /> : null}

      {download.error ? (
        <p
          className={s === "failed" ? "text-xs text-destructive" : "text-xs text-warning"}
          role="note"
        >
          {download.error}
        </p>
      ) : null}

      <div className="flex flex-wrap gap-2">
        {s === "pending" || s === "downloading" ? (
          <Button
            variant="outline"
            size="sm"
            onClick={() => change.mutate("pause")}
            disabled={busy}
          >
            <PauseIcon aria-hidden="true" />
            {t("pause")}
          </Button>
        ) : null}
        {s === "paused" || s === "failed" ? (
          <Button size="sm" onClick={() => change.mutate("resume")} disabled={busy}>
            {s === "failed" ? <RotateCwIcon aria-hidden="true" /> : <PlayIcon aria-hidden="true" />}
            {s === "failed" ? t("retry") : t("resume")}
          </Button>
        ) : null}
        {s !== "completed" ? (
          <ConfirmButton
            label={t("cancel")}
            title={t("cancelTitle")}
            description={t("cancelDescription")}
            confirm={t("cancelConfirm")}
            icon={<XIcon aria-hidden="true" />}
            onConfirm={() => change.mutate("cancel")}
            disabled={busy}
          />
        ) : (
          <ConfirmButton
            label={t("delete")}
            title={t("deleteTitle")}
            description={t("deleteDescription")}
            confirm={t("deleteConfirm")}
            icon={<Trash2Icon aria-hidden="true" />}
            onConfirm={() => remove.mutate()}
            disabled={busy}
          />
        )}
      </div>
      <MutationError error={change.error ?? remove.error} />
    </div>
  );
}

/** Bir sürümün indirme durumu ve kontrolleri. */
export function DownloadSection({
  modelKey,
  version,
}: {
  modelKey: string;
  version: ModelVersionDetail;
}) {
  if (version.download)
    return <ActiveDownload key={version.download.id} download={version.download} />;
  return <StartDownload modelKey={modelKey} version={version} />;
}
