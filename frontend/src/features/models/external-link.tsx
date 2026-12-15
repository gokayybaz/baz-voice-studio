"use client";

import { ExternalLinkIcon } from "lucide-react";
import { useTranslations } from "next-intl";
import type { ReactNode } from "react";

/** Dış bağlantı: yeni sekmede, yönlendiren bilgisi gönderilmeden. */
export function ExternalLink({ href, children }: { href: string; children: ReactNode }) {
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
