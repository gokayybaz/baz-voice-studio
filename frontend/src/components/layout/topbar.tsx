"use client";

import { MenuIcon, PanelRightIcon } from "lucide-react";
import { useTranslations } from "next-intl";
import { Suspense } from "react";

import { Button } from "@/components/ui/button";
import { usePathname } from "@/i18n/navigation";
import { useUiStore } from "@/stores/ui";

import { LocaleSwitcher } from "./locale-switcher";
import { findActiveItem, navGroups } from "./nav";
import { ThemeToggle } from "./theme-toggle";

/**
 * Üst çubuk. Arama, bildirimler ve aktif model göstergesi ilgili özellikler
 * hazır olduğunda eklenecek; işlevsiz düğme gösterilmez.
 */
export function Topbar() {
  const t = useTranslations();
  const setMobileNavOpen = useUiStore((s) => s.setMobileNavOpen);
  const inspectorAvailable = useUiStore((s) => s.inspectorMounted > 0);
  const inspectorOpen = useUiStore((s) => s.inspectorOpen);
  const setInspectorOpen = useUiStore((s) => s.setInspectorOpen);

  return (
    <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center gap-2 border-b bg-background/95 px-4 backdrop-blur-sm supports-[backdrop-filter]:bg-background/80">
      <Button
        variant="ghost"
        size="icon"
        className="lg:hidden"
        onClick={() => setMobileNavOpen(true)}
        aria-label={t("shell.openMenu")}
      >
        <MenuIcon aria-hidden="true" />
      </Button>

      <div className="min-w-0 flex-1">
        <Suspense fallback={null}>
          <Breadcrumb />
        </Suspense>
      </div>

      <div className="flex items-center gap-1">
        {inspectorAvailable ? (
          <Button
            variant="ghost"
            size="icon"
            onClick={() => setInspectorOpen(!inspectorOpen)}
            aria-label={inspectorOpen ? t("shell.closeInspector") : t("shell.openInspector")}
            aria-pressed={inspectorOpen}
          >
            <PanelRightIcon aria-hidden="true" />
          </Button>
        ) : null}
        <Suspense fallback={null}>
          <LocaleSwitcher />
        </Suspense>
        <ThemeToggle />
      </div>
    </header>
  );
}

function Breadcrumb() {
  const t = useTranslations();
  const active = findActiveItem(usePathname());
  if (!active) return null;
  const group = navGroups.find((g) => g.items.includes(active));
  return (
    <nav aria-label={t("shell.breadcrumb")}>
      <ol className="flex items-center gap-1.5 text-sm">
        {group ? (
          <li className="hidden text-muted-foreground sm:block">
            {t(`nav.groups.${group.key}`)}
            <span aria-hidden="true" className="ml-1.5">
              /
            </span>
          </li>
        ) : null}
        <li aria-current="page" className="truncate font-medium">
          {t(`pages.${active.key}.title`)}
        </li>
      </ol>
    </nav>
  );
}
