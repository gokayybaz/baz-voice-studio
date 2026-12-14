"use client";

import { ExternalLinkIcon, FileIcon } from "lucide-react";
import { useFormatter, useLocale, useTranslations } from "next-intl";
import type { ReactNode } from "react";

import { ErrorState } from "@/components/feedback/error-state";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError, type ModelDetail, type ModelVersionDetail } from "@/lib/api/client";
import { formatBytes } from "@/lib/format/bytes";

import { CommercialBadge, DeviceStatusBadge, RemoteCodeBadge, SupportBadge } from "./badges";
import { DownloadSection } from "./download-section";
import { DEVICES } from "./filters";
import { HubCheckButton, HubSection } from "./hub-section";
import { useModel } from "./queries";
import { languageName } from "./summary";

/** Dış bağlantı: yeni sekmede, yönlendiren bilgisi gönderilmeden. */
function ExternalLink({ href, children }: { href: string; children: ReactNode }) {
  const t = useTranslations("models.detail");
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-1 break-all text-primary underline-offset-4 hover:underline"
    >
      {children}
      <ExternalLinkIcon aria-hidden="true" className="size-3 shrink-0" />
      <span className="sr-only">{t("external")}</span>
    </a>
  );
}

function Block({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="space-y-2">
      <h4 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
        {title}
      </h4>
      {children}
    </section>
  );
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[7.5rem_1fr] gap-2 py-1">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="min-w-0">{children}</dd>
    </div>
  );
}

function useDate() {
  const format = useFormatter();
  return (iso: string) =>
    format.dateTime(new Date(iso.length === 10 ? `${iso}T00:00:00Z` : iso), {
      dateStyle: "long",
      timeZone: "UTC",
    });
}

function VersionSection({ modelKey, version }: { modelKey: string; version: ModelVersionDetail }) {
  const t = useTranslations("models");
  const locale = useLocale();
  const date = useDate();
  const number = useFormatter();
  const { repository, revision } = version.source;

  return (
    <section className="space-y-4" data-version={version.version}>
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="text-sm">{t("detail.version", { version: version.version })}</h3>
        {version.catalog_status === "removed" ? (
          <Badge variant="neutral">{t("detail.removed")}</Badge>
        ) : null}
      </div>

      <dl className="text-sm">
        <Fact label={t("detail.runtime")}>
          <span className="font-mono">{version.runtime}</span>
        </Fact>
        <Fact label={t("detail.repository")}>
          <ExternalLink href={`https://huggingface.co/${repository}/tree/${revision}`}>
            <span className="font-mono">{repository}</span>
          </ExternalLink>
        </Fact>
        <Fact label={t("detail.revision")}>
          <code className="font-mono text-xs break-all select-all">{revision}</code>
        </Fact>
        {version.parameter_count ? (
          <Fact label={t("detail.parameters")}>
            <span className="font-mono tabular-nums">
              {number.number(version.parameter_count, { notation: "compact" })}
            </span>
          </Fact>
        ) : null}
        <Fact label={t("detail.downloadSize")}>
          <span className="font-mono tabular-nums">
            {formatBytes(version.download_size_bytes, locale, { binary: false })}
          </span>
          <span className="block text-xs text-muted-foreground">
            {t("detail.downloadSizeNote")}
          </span>
        </Fact>
        <Fact label={t("detail.remoteCode")}>
          {version.trust_remote_code ? (
            <div className="space-y-1">
              <RemoteCodeBadge />
              <p className="text-xs text-muted-foreground">{t("detail.remoteCodeYes")}</p>
            </div>
          ) : (
            t("detail.remoteCodeNo")
          )}
        </Fact>
      </dl>

      {version.catalog_status === "active" || version.download ? (
        <Block title={t("download.title")}>
          <DownloadSection modelKey={modelKey} version={version} />
        </Block>
      ) : null}

      {version.catalog_status === "active" || version.hub ? (
        <Block title={t("hub.title")}>
          <HubSection hub={version.hub} />
        </Block>
      ) : null}

      {version.capabilities.length > 0 ? (
        <Block title={t("detail.capabilities")}>
          <ul className="flex flex-wrap gap-1.5">
            {version.capabilities.map((c) => (
              <li key={c}>
                <Badge variant="outline" className="font-mono">
                  {c}
                </Badge>
              </li>
            ))}
          </ul>
        </Block>
      ) : null}

      <Block title={t("detail.devices")}>
        <ul className="divide-y rounded-md border">
          {DEVICES.map((device) => {
            const status = version.devices[device];
            return (
              <li key={device} className="space-y-1 px-3 py-2" data-device={device}>
                <div className="flex items-center justify-between gap-2">
                  <span className="font-mono text-sm uppercase">{device}</span>
                  <DeviceStatusBadge value={status} />
                </div>
                <p className="text-xs text-muted-foreground">{t(`deviceStatusHelp.${status}`)}</p>
              </li>
            );
          })}
        </ul>
      </Block>

      <Block title={t("detail.languages")}>
        {version.languages.length > 0 ? (
          <ul className="grid grid-cols-1 gap-1.5 sm:grid-cols-2 lg:grid-cols-1">
            {version.languages.map((l) => (
              <li key={l.code} className="flex items-center justify-between gap-2 text-sm">
                <span>
                  {languageName(l.code, locale)}{" "}
                  <span className="font-mono text-xs text-muted-foreground">{l.code}</span>
                </span>
                <SupportBadge value={l.support} />
              </li>
            ))}
          </ul>
        ) : null}
        <p className="text-xs text-muted-foreground">
          {version.languages_source ? (
            <>
              <ExternalLink href={version.languages_source.url}>
                {t("detail.languagesSource")}
              </ExternalLink>{" "}
              · {t("detail.checkedAt", { date: date(version.languages_source.checked_at) })}
            </>
          ) : (
            t("detail.languagesSourceMissing")
          )}
        </p>
      </Block>

      <Block title={t("detail.files")}>
        <ul className="space-y-2">
          {version.files.map((f) => (
            <li key={f.path} className="space-y-0.5 text-sm">
              <div className="flex items-center justify-between gap-2">
                <span className="flex min-w-0 items-center gap-1.5">
                  <FileIcon
                    aria-hidden="true"
                    className="size-3.5 shrink-0 text-muted-foreground"
                  />
                  <span className="truncate font-mono text-xs">{f.path}</span>
                </span>
                <span className="shrink-0 font-mono text-xs tabular-nums">
                  {formatBytes(f.size_bytes, locale, { binary: false })}
                </span>
              </div>
              <p className="truncate font-mono text-xs text-muted-foreground" title={f.sha256}>
                {f.sha256 ? `sha256 ${f.sha256}` : t("detail.noChecksum")}
              </p>
            </li>
          ))}
        </ul>
      </Block>
    </section>
  );
}

function DetailBody({ model }: { model: ModelDetail }) {
  const t = useTranslations("models");
  const locale = useLocale();
  const date = useDate();
  const format = useFormatter();
  const { license } = model;
  // En yeni sürüm üstte; kaldırılmış sürümler etkinlerin ardından.
  const versions = [...model.versions]
    .reverse()
    .sort((a, b) =>
      a.catalog_status === b.catalog_status ? 0 : a.catalog_status === "active" ? -1 : 1,
    );

  return (
    <article className="space-y-5" aria-labelledby="model-detail-name">
      <header className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <h3 id="model-detail-name" className="text-base">
            {model.name}
          </h3>
          <Badge variant="outline">{t(`task.${model.task}`)}</Badge>
        </div>
        <p className="text-xs text-muted-foreground">
          {model.provider} · <span className="font-mono">{model.key}</span>
        </p>
        <p className="text-sm">{locale === "en" ? model.description.en : model.description.tr}</p>
        {model.homepage ? (
          <p className="text-sm">
            <ExternalLink href={model.homepage}>{t("detail.homepage")}</ExternalLink>
          </p>
        ) : null}
      </header>

      <Block title={t("detail.license")}>
        <div className="space-y-2 text-sm">
          <p>
            {license.name}{" "}
            <span className="font-mono text-xs text-muted-foreground">{license.id}</span>
          </p>
          <CommercialBadge value={license.commercial_use} />
          <p className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground">
            <ExternalLink href={license.url}>{t("detail.licenseText")}</ExternalLink>
            <span>
              <ExternalLink href={license.source.url}>{t("detail.source")}</ExternalLink> ·{" "}
              {t("detail.checkedAt", { date: date(license.source.checked_at) })}
            </span>
          </p>
        </div>
      </Block>

      {model.catalog_status === "active" ? (
        <Block title={t("hub.title")}>
          <HubCheckButton modelKey={model.key} />
        </Block>
      ) : null}

      {versions.map((v) => (
        <div key={v.version} className="space-y-5">
          <Separator />
          <VersionSection modelKey={model.key} version={v} />
        </div>
      ))}

      <Separator />
      <footer className="space-y-1 text-xs text-muted-foreground">
        <p>
          {t("detail.syncedAt", {
            date: format.dateTime(new Date(model.synced_at), {
              dateStyle: "medium",
              timeStyle: "short",
            }),
          })}
        </p>
        <p>
          {t("detail.catalogFile")}:{" "}
          <span className="font-mono">registry/catalog/{model.catalog_file}</span>
        </p>
      </footer>
    </article>
  );
}

/** Sağ paneldeki model ayrıntısı: yükleniyor / bulunamadı / hata / başarılı. */
export function ModelDetailPanel({ modelKey }: { modelKey: string | undefined }) {
  const t = useTranslations("models");
  const query = useModel(modelKey);

  if (!modelKey) {
    return <p className="text-sm text-muted-foreground">{t("detail.select")}</p>;
  }
  if (query.isPending) {
    return (
      <div className="space-y-3" aria-busy="true">
        <Skeleton className="h-5 w-2/3" />
        <Skeleton className="h-4 w-1/2" />
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-32 w-full" />
      </div>
    );
  }
  if (query.isError) {
    const error = query.error;
    const notFound = error instanceof ApiError && error.status === 404;
    return (
      <ErrorState
        title={t("error.detailTitle")}
        message={notFound ? t("error.notFound") : error.message}
        requestId={error instanceof ApiError ? error.requestId : undefined}
        onRetry={notFound ? undefined : () => void query.refetch()}
        retrying={query.isFetching}
      />
    );
  }
  return <DetailBody model={query.data} />;
}
