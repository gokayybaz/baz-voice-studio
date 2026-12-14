"use client";

import { useLocale, useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { Card } from "@/components/ui/card";
import type { ModelSummary } from "@/lib/api/client";
import { formatBytes } from "@/lib/format/bytes";
import { cn } from "@/lib/utils";

import { CommercialBadge, RemoteCodeBadge, SupportBadge, UntestedBadge } from "./badges";
import { bestLanguageSupport, deviceSummary, languageCodes } from "./summary";

const deviceList = (devices: string[]) => devices.map((d) => d.toUpperCase()).join(", ");

/**
 * Katalogdaki bir model. Kartın tamamı tıklanabilir (başlıktaki düğme kartı
 * kaplar); klavyede tek sekme durağıdır. Seçili kart `aria-current` taşır.
 */
export function ModelCard({
  model,
  selected,
  onSelect,
}: {
  model: ModelSummary;
  selected: boolean;
  onSelect: (key: string) => void;
}) {
  const t = useTranslations("models");
  const locale = useLocale();
  const description = locale === "en" ? model.description.en : model.description.tr;
  const turkish = bestLanguageSupport(model.versions, "tr");
  const languages = languageCodes(model.versions).length;
  const devices = deviceSummary(model);
  const latest = model.versions.at(-1);
  const remoteCode = model.versions.some((v) => v.trust_remote_code);

  return (
    <Card
      data-model={model.key}
      className={cn(
        "relative gap-3 px-5 py-4 transition-colors hover:bg-accent/40",
        "has-[button:focus-visible]:ring-[3px] has-[button:focus-visible]:ring-ring/50",
        selected && "border-primary",
      )}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 space-y-0.5">
          <h2 className="text-base">
            <button
              type="button"
              onClick={() => onSelect(model.key)}
              aria-current={selected ? "true" : undefined}
              className="text-left outline-none after:absolute after:inset-0 after:rounded-xl after:content-['']"
            >
              {model.name}
            </button>
          </h2>
          <p className="text-xs text-muted-foreground">
            {model.provider} · <span className="font-mono">{model.key}</span>
          </p>
        </div>
        <Badge variant="outline">{t(`task.${model.task}`)}</Badge>
      </div>

      <p className="line-clamp-2 text-sm text-muted-foreground">{description}</p>

      <div className="flex flex-wrap gap-1.5">
        <CommercialBadge value={model.license.commercial_use} />
        {turkish ? (
          <SupportBadge
            value={turkish}
            label={`${t("card.turkish")} · ${t(`support.${turkish}`)}`}
          />
        ) : (
          <Badge variant="neutral">{t("card.turkishNone")}</Badge>
        )}
        {devices.verified.length > 0 ? (
          <Badge variant="success">
            {t("card.verifiedOn", { devices: deviceList(devices.verified) })}
          </Badge>
        ) : (
          <UntestedBadge />
        )}
        {devices.claimed.length > 0 ? (
          <Badge variant="info">
            {t("card.claimedOn", { devices: deviceList(devices.claimed) })}
          </Badge>
        ) : null}
        {remoteCode ? <RemoteCodeBadge /> : null}
      </div>

      <ul className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
        <li>
          {t("card.license")}: <span className="text-foreground">{model.license.name}</span>
        </li>
        <li>{t("card.languages", { count: languages })}</li>
        {latest ? (
          <li>
            {t("card.downloadSize")}:{" "}
            <span className="font-mono text-foreground tabular-nums">
              {formatBytes(latest.download_size_bytes, locale, { binary: false })}
            </span>
          </li>
        ) : null}
        {model.versions.length > 1 ? (
          <li>{t("card.versions", { count: model.versions.length })}</li>
        ) : null}
      </ul>
    </Card>
  );
}
