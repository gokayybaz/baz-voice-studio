"use client";

import { LanguagesIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { useLocale, useTranslations } from "next-intl";
import { useTransition } from "react";

import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { usePathname } from "@/i18n/navigation";
import { type Locale, routing } from "@/i18n/routing";

/** Dil adları her zaman kendi dillerinde yazılır. */
const localeNames: Record<Locale, string> = { tr: "Türkçe", en: "English" };

/**
 * Hedef adres doğrudan hesaplanır: varsayılan dil (tr) öneksiz, diğerleri önekli.
 * next-intl'in `/tr/...` adresine gidip sunucu yönlendirmesine güvenmek, istemci
 * yönlendiricisi statik sayfayı önbellekten açtığında adresi `/tr/...` bırakıyordu.
 */
export function localizedPath(pathname: string, locale: Locale): string {
  if (locale === routing.defaultLocale) return pathname;
  return pathname === "/" ? `/${locale}` : `/${locale}${pathname}`;
}

export function LocaleSwitcher() {
  const t = useTranslations("shell");
  const locale = useLocale();
  const router = useRouter();
  const pathname = usePathname();
  const [pending, startTransition] = useTransition();

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="sm"
          aria-label={`${t("language")}: ${localeNames[locale]}`}
          disabled={pending}
        >
          <LanguagesIcon aria-hidden="true" />
          <span className="font-mono text-xs uppercase">{locale}</span>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuLabel>{t("language")}</DropdownMenuLabel>
        <DropdownMenuRadioGroup
          value={locale}
          onValueChange={(next) => {
            startTransition(() => router.replace(localizedPath(pathname, next as Locale)));
          }}
        >
          {routing.locales.map((l) => (
            <DropdownMenuRadioItem key={l} value={l} lang={l}>
              {localeNames[l]}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
