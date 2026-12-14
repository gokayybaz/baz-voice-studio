"use client";

import {
  BanIcon,
  CircleCheckIcon,
  CircleDashedIcon,
  CircleHelpIcon,
  CircleXIcon,
  type LucideIcon,
  MegaphoneIcon,
  TriangleAlertIcon,
  UsersIcon,
  FlaskConicalIcon,
} from "lucide-react";
import { useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import type { CommercialUse, DeviceStatus, LanguageSupport } from "@/lib/api/client";

type Variant = "success" | "warning" | "danger" | "info" | "neutral";
type Look = { variant: Variant; Icon: LucideIcon };

/** Durumlar renkle birlikte simge ve metinle iletilir (WCAG 1.4.1). */
const commercialLook: Record<CommercialUse, Look> = {
  allowed: { variant: "success", Icon: CircleCheckIcon },
  not_allowed: { variant: "danger", Icon: BanIcon },
  unknown: { variant: "warning", Icon: CircleHelpIcon },
};

const deviceLook: Record<DeviceStatus, Look> = {
  verified: { variant: "success", Icon: CircleCheckIcon },
  claimed: { variant: "info", Icon: MegaphoneIcon },
  untested: { variant: "neutral", Icon: CircleDashedIcon },
  unsupported: { variant: "danger", Icon: CircleXIcon },
};

const supportLook: Record<LanguageSupport, Look> = {
  official: { variant: "success", Icon: CircleCheckIcon },
  community: { variant: "info", Icon: UsersIcon },
  experimental: { variant: "warning", Icon: FlaskConicalIcon },
  unverified: { variant: "neutral", Icon: CircleHelpIcon },
};

function LookBadge({ look, label, ...rest }: { look: Look; label: string; "data-value"?: string }) {
  const { variant, Icon } = look;
  return (
    <Badge variant={variant} {...rest}>
      <Icon aria-hidden="true" />
      {label}
    </Badge>
  );
}

export function CommercialBadge({ value }: { value: CommercialUse }) {
  const t = useTranslations("models.commercial");
  return <LookBadge look={commercialLook[value]} label={t(value)} data-value={value} />;
}

export function DeviceStatusBadge({ value }: { value: DeviceStatus }) {
  const t = useTranslations("models.deviceStatus");
  return <LookBadge look={deviceLook[value]} label={t(value)} data-value={value} />;
}

/** Dil destek seviyesi; `label` verilirse (ör. "Türkçe · Resmi") onu yazar. */
export function SupportBadge({ value, label }: { value: LanguageSupport; label?: string }) {
  const t = useTranslations("models.support");
  return <LookBadge look={supportLook[value]} label={label ?? t(value)} data-value={value} />;
}

/** Hiçbir cihazda doğrulanmamış model: bilinçli olarak nötr değil, uyarı tonunda. */
export function UntestedBadge() {
  const t = useTranslations("models.card");
  return <LookBadge look={{ variant: "warning", Icon: TriangleAlertIcon }} label={t("untested")} />;
}

export function RemoteCodeBadge() {
  const t = useTranslations("models.card");
  return (
    <LookBadge look={{ variant: "danger", Icon: TriangleAlertIcon }} label={t("remoteCode")} />
  );
}
