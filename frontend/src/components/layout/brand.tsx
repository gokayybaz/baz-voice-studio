import { AudioWaveformIcon } from "lucide-react";
import { useTranslations } from "next-intl";

import { Link } from "@/i18n/navigation";
import { cn } from "@/lib/utils";

export function Brand({ collapsed = false }: { collapsed?: boolean }) {
  const t = useTranslations("app");
  return (
    <Link
      href="/"
      className={cn(
        "flex h-8 items-center gap-2 rounded-md px-2 font-semibold tracking-[-0.01em] focus-visible:ring-2 focus-visible:ring-sidebar-ring focus-visible:outline-none",
        collapsed && "justify-center px-0",
      )}
    >
      <span className="flex size-6 shrink-0 items-center justify-center rounded-md bg-primary text-primary-foreground">
        <AudioWaveformIcon aria-hidden="true" className="size-4" />
      </span>
      <span className={cn("truncate", collapsed && "sr-only")}>{t("name")}</span>
    </Link>
  );
}
