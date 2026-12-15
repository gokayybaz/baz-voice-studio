"use client";

import {
  CircleAlertIcon,
  CircleCheckIcon,
  DownloadIcon,
  PauseIcon,
  PlayIcon,
  RotateCwIcon,
  ShieldAlertIcon,
  ShieldCheckIcon,
  Trash2Icon,
  XIcon,
} from "lucide-react";
import { useFormatter, useLocale, useTranslations } from "next-intl";
import { type ReactNode, useId, useState } from "react";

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
import type { ModelDetail, ModelDownload, ModelVersionDetail } from "@/lib/api/client";
import { formatBytes } from "@/lib/format/bytes";
import { formatDuration } from "@/lib/format/duration";

import { CommercialBadge } from "./badges";
import { ExternalLink } from "./external-link";
import {
  useAcceptLicense,
  useChangeDownload,
  useDeleteDownload,
  useRevokeLicense,
  useStartDownload,
} from "./queries";

function useBytes() {
  const locale = useLocale();
  return (n: number) => formatBytes(n, locale, { binary: false });
}

export function MutationError({ error }: { error: Error | null }) {
  const t = useTranslations("models.download");
  if (!error) return null;
  return (
    <p role="alert" className="text-xs text-destructive">
      {t("actionFailed", { error: error.message })}
    </p>
  );
}

/** Geri alınamayan işlem (iptal, silme) için onay penceresi. */
export function ConfirmButton({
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

/**
 * Lisans onay penceresi (ADR-029). Kullanıcı kutuyu işaretleyip onaylayınca
 * kabul kaydedilir, ardından asıl işlem (indirme ya da devam) yapılır.
 */
function LicenseDialog({
  model,
  open,
  onOpenChange,
  confirmLabel,
  onAccepted,
}: {
  model: ModelDetail;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  confirmLabel: string;
  onAccepted: () => void;
}) {
  const t = useTranslations("models.license");
  const accept = useAcceptLicense(model.key);
  const [agreed, setAgreed] = useState(false);
  const checkboxId = useId();
  const { license } = model;
  const warning = license.commercial_use !== "allowed";
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          setAgreed(false);
          accept.reset();
        }
        onOpenChange(next);
      }}
    >
      <DialogContent closeLabel={t("close")}>
        <DialogHeader>
          <DialogTitle>{t("dialogTitle", { name: model.name })}</DialogTitle>
          <DialogDescription>{t("dialogDescription")}</DialogDescription>
        </DialogHeader>
        <div className="space-y-3 text-sm" data-license-dialog>
          <p>
            {license.name}{" "}
            <span className="font-mono text-xs text-muted-foreground">{license.id}</span>
          </p>
          <CommercialBadge value={license.commercial_use} />
          <p
            role={warning ? "note" : undefined}
            className={
              warning
                ? "flex gap-2 rounded-md border border-warning/40 bg-warning/10 p-2 text-xs"
                : "text-xs text-muted-foreground"
            }
          >
            {warning ? (
              <ShieldAlertIcon aria-hidden="true" className="size-4 shrink-0 text-warning" />
            ) : null}
            {t(`commercialWarning.${license.commercial_use}`)}
          </p>
          <p className="text-xs">
            <ExternalLink href={license.url}>{t("read")}</ExternalLink>
          </p>
          <div className="flex items-start gap-2">
            <input
              id={checkboxId}
              type="checkbox"
              checked={agreed}
              onChange={(e) => setAgreed(e.target.checked)}
              className="mt-0.5 size-4 accent-primary"
            />
            <label htmlFor={checkboxId} className="text-sm">
              {t("agree")}
            </label>
          </div>
          <MutationError error={accept.error} />
        </div>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="outline">{t("cancel")}</Button>
          </DialogClose>
          <Button
            disabled={!agreed || accept.isPending}
            onClick={() =>
              accept.mutate(undefined, {
                onSuccess: () => {
                  onOpenChange(false);
                  setAgreed(false);
                  onAccepted();
                },
              })
            }
          >
            {confirmLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function StartDownload({ model, version }: { model: ModelDetail; version: ModelVersionDetail }) {
  const t = useTranslations("models.download");
  const tl = useTranslations("models.license");
  const bytes = useBytes();
  const start = useStartDownload(model.key, version.version);
  const [asking, setAsking] = useState(false);
  const accepted = !!model.license_acceptance;
  return (
    <div className="space-y-2">
      <p className="text-xs text-muted-foreground">{t("explain")}</p>
      {!accepted ? <p className="text-xs text-muted-foreground">{tl("notAccepted")}</p> : null}
      <Button
        size="sm"
        onClick={() => (accepted ? start.mutate() : setAsking(true))}
        disabled={start.isPending}
      >
        <DownloadIcon aria-hidden="true" />
        {t("start", { size: bytes(version.download_size_bytes) })}
      </Button>
      <MutationError error={start.error} />
      <LicenseDialog
        model={model}
        open={asking}
        onOpenChange={setAsking}
        confirmLabel={tl("acceptAndDownload")}
        onAccepted={() => start.mutate()}
      />
    </div>
  );
}

function ProgressView({ download }: { download: ModelDownload }) {
  const t = useTranslations("models.download");
  const format = useFormatter();
  const locale = useLocale();
  const bytes = useBytes();
  // Doğrulanırken çubuk okunan baytı gösterir; öteki durumlarda inen baytı.
  const verifying = download.status === "verifying";
  const done = verifying ? download.bytes_verified : download.bytes_done;
  const total = verifying ? Math.max(download.bytes_to_verify, 1) : download.bytes_total;
  const percent = Math.min((done / total) * 100, 100);
  const live = download.status === "downloading" || verifying;
  const speed = live ? download.speed_bps : undefined;
  const remaining = speed && speed > 0 ? (total - done) / speed : undefined;
  return (
    <div className="space-y-1.5">
      <Progress
        value={Math.round(percent)}
        aria-label={verifying ? t("verifyLabel") : t("progressLabel")}
        aria-valuetext={t(verifying ? "verifyText" : "progressText", {
          percent: format.number(percent / 100, { style: "percent" }),
        })}
      />
      <p className="flex flex-wrap justify-between gap-x-3 text-xs text-muted-foreground tabular-nums">
        <span>
          {t("bytes", { done: bytes(done), total: bytes(total) })} ·{" "}
          {format.number(percent / 100, { style: "percent", maximumFractionDigits: 1 })}
        </span>
        {speed !== undefined ? (
          <span>
            {t(verifying ? "readSpeed" : "speed", { speed: bytes(speed) })}
            {remaining !== undefined
              ? ` · ${t("remaining", { time: formatDuration(remaining, locale) })}`
              : null}
          </span>
        ) : null}
      </p>
      {live && download.current_file ? (
        <p className="truncate text-xs text-muted-foreground">
          {verifying ? t("currentVerifyFile") : t("currentFile")}{" "}
          <span className="font-mono">{download.current_file}</span>
        </p>
      ) : null}
    </div>
  );
}

const statusVariant = {
  pending: "neutral",
  downloading: "info",
  verifying: "info",
  paused: "warning",
  completed: "success",
  unverified: "warning",
  failed: "danger",
  cancelled: "neutral",
} as const;

function ActiveDownload({ model, download }: { model: ModelDetail; download: ModelDownload }) {
  const t = useTranslations("models.download");
  const tl = useTranslations("models.license");
  const format = useFormatter();
  const change = useChangeDownload(download);
  const remove = useDeleteDownload(download);
  const [asking, setAsking] = useState(false);
  const busy = change.isPending || remove.isPending;
  // 02.05'te doğrulama olmadan tamamlanmış indirme ayrı bir durum gibi gösterilir.
  const s =
    download.status === "completed" && !download.verified_at ? "unverified" : download.status;
  const done = s === "completed" || s === "unverified";
  const resume = () => (model.license_acceptance ? change.mutate("resume") : setAsking(true));

  return (
    <div className="space-y-2" data-download={s}>
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant={statusVariant[s]} data-value={s}>
          {s === "completed" ? <ShieldCheckIcon aria-hidden="true" /> : null}
          {s === "unverified" ? <CircleCheckIcon aria-hidden="true" /> : null}
          {s === "failed" ? <CircleAlertIcon aria-hidden="true" /> : null}
          {t(`status.${s}`)}
        </Badge>
        {done && download.finished_at ? (
          <span className="text-xs text-muted-foreground">
            {format.dateTime(new Date(download.finished_at), {
              dateStyle: "medium",
              timeStyle: "short",
            })}
          </span>
        ) : null}
      </div>
      <p className="text-xs text-muted-foreground">{t(`help.${s}`)}</p>
      {s === "completed" ? (
        <p className="text-xs text-muted-foreground">
          {t("verifiedSummary", {
            hashed: download.files_hashed,
            small: download.files_total - download.files_hashed,
          })}
        </p>
      ) : null}

      {!done ? <ProgressView download={download} /> : null}

      {download.error ? (
        <p
          className={s === "failed" ? "text-xs text-destructive" : "text-xs text-warning"}
          role="note"
        >
          {download.error}
        </p>
      ) : null}

      <div className="flex flex-wrap gap-2">
        {s === "pending" || s === "downloading" || s === "verifying" ? (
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
          <Button size="sm" onClick={resume} disabled={busy}>
            {s === "failed" ? <RotateCwIcon aria-hidden="true" /> : <PlayIcon aria-hidden="true" />}
            {s === "failed" ? t("retry") : t("resume")}
          </Button>
        ) : null}
        {s === "unverified" ? (
          <Button size="sm" onClick={() => change.mutate("verify")} disabled={busy}>
            <ShieldCheckIcon aria-hidden="true" />
            {t("verify")}
          </Button>
        ) : null}
        {!done ? (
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
      <LicenseDialog
        model={model}
        open={asking}
        onOpenChange={setAsking}
        confirmLabel={tl("acceptAndResume")}
        onAccepted={() => change.mutate("resume")}
      />
    </div>
  );
}

/** Lisans bloğundaki kabul durumu; kabul edilmişse geri alınabilir. */
export function LicenseAcceptanceStatus({ model }: { model: ModelDetail }) {
  const t = useTranslations("models.license");
  const format = useFormatter();
  const revoke = useRevokeLicense(model.key);
  const acceptance = model.license_acceptance;
  if (!acceptance) {
    return model.catalog_status === "active" ? (
      <p className="text-xs text-muted-foreground" data-license-acceptance="none">
        {t("notAccepted")}
      </p>
    ) : null;
  }
  return (
    <div className="space-y-1.5" data-license-acceptance="accepted">
      <p className="flex items-center gap-1.5 text-xs text-success">
        <ShieldCheckIcon aria-hidden="true" className="size-3.5" />
        {t("accepted", {
          date: format.dateTime(new Date(acceptance.accepted_at), {
            dateStyle: "medium",
            timeStyle: "short",
          }),
        })}
      </p>
      <p className="text-xs text-muted-foreground">{t("revokeHelp")}</p>
      <Button
        variant="outline"
        size="sm"
        onClick={() => revoke.mutate()}
        disabled={revoke.isPending}
      >
        {t("revoke")}
      </Button>
      <MutationError error={revoke.error} />
    </div>
  );
}

/** Bir sürümün indirme durumu ve kontrolleri. */
export function DownloadSection({
  model,
  version,
}: {
  model: ModelDetail;
  version: ModelVersionDetail;
}) {
  if (version.download)
    return <ActiveDownload key={version.download.id} model={model} download={version.download} />;
  return <StartDownload model={model} version={version} />;
}
