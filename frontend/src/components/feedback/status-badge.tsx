import { CircleAlertIcon, CircleCheckIcon, CircleDashedIcon, CircleXIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";

export type Status = "ok" | "degraded" | "down" | "unknown";

const config = {
  ok: { label: "Çalışıyor", variant: "success", Icon: CircleCheckIcon },
  degraded: { label: "Kısıtlı", variant: "warning", Icon: CircleAlertIcon },
  down: { label: "Erişilemiyor", variant: "danger", Icon: CircleXIcon },
  unknown: { label: "Bilinmiyor", variant: "neutral", Icon: CircleDashedIcon },
} as const;

/**
 * Servis/bileşen durumu. Durum yalnızca renkle değil, simge ve metinle de
 * iletilir (renk körlüğü, WCAG 1.4.1).
 */
export function StatusBadge({ status, label }: { status: Status; label?: string }) {
  const { label: defaultLabel, variant, Icon } = config[status];
  return (
    <Badge variant={variant} data-status={status}>
      <Icon aria-hidden="true" />
      {label ?? defaultLabel}
    </Badge>
  );
}
