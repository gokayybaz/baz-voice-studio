"use client";

import { useTranslations } from "next-intl";
import { Suspense } from "react";

import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { Link, usePathname } from "@/i18n/navigation";
import { cn } from "@/lib/utils";

import { findActiveItem, navGroups } from "./nav";

/**
 * Gruplu gezinme listesi. Masaüstü kenar çubuğunda ve mobil çekmecede aynı bileşen
 * kullanılır. Daraltılmışken yalnızca simgeler görünür, adlar ipucunda ve
 * erişilebilir adda kalır.
 */
type NavProps = { collapsed?: boolean; onNavigate?: () => void };

export function SidebarNav(props: NavProps) {
  // Adresi build sırasında bilinmeyen sayfalarda (ör. /voices/[id]) liste önce aktif
  // öğesiz render edilir, adres istemcide okununca işaretlenir.
  return (
    <Suspense fallback={<NavList {...props} activeKey={undefined} />}>
      <ActiveNavList {...props} />
    </Suspense>
  );
}

function ActiveNavList(props: NavProps) {
  return <NavList {...props} activeKey={findActiveItem(usePathname())?.key} />;
}

function NavList({
  collapsed = false,
  onNavigate,
  activeKey,
}: NavProps & { activeKey: string | undefined }) {
  const t = useTranslations();

  return (
    <nav aria-label={t("nav.label")} className="flex flex-col gap-4">
      {navGroups.map((group) => {
        const headingId = `nav-group-${group.key}`;
        return (
          <div key={group.key} className="flex flex-col gap-1">
            <p
              id={headingId}
              className={cn(
                "px-3 text-xs font-medium text-muted-foreground",
                collapsed && "sr-only",
              )}
            >
              {t(`nav.groups.${group.key}`)}
            </p>
            <ul aria-labelledby={headingId} className="flex flex-col gap-0.5">
              {group.items.map(({ key, href, icon: Icon }) => {
                const label = t(`pages.${key}.title`);
                const isActive = activeKey === key;
                const link = (
                  <Link
                    href={href}
                    onClick={onNavigate}
                    aria-current={isActive ? "page" : undefined}
                    className={cn(
                      "flex h-8 items-center gap-3 rounded-md px-3 text-sm text-sidebar-foreground/90 transition-colors duration-(--duration-fast)",
                      "hover:bg-sidebar-accent hover:text-sidebar-accent-foreground",
                      "focus-visible:ring-2 focus-visible:ring-sidebar-ring focus-visible:outline-none",
                      isActive && "bg-sidebar-accent font-medium text-sidebar-accent-foreground",
                      collapsed && "justify-center px-0",
                    )}
                  >
                    <Icon
                      aria-hidden="true"
                      className={cn(
                        "size-4 shrink-0",
                        isActive ? "text-sidebar-primary" : "text-muted-foreground",
                      )}
                    />
                    <span className={cn("truncate", collapsed && "sr-only")}>{label}</span>
                  </Link>
                );
                return (
                  <li key={key}>
                    {collapsed ? (
                      <Tooltip>
                        <TooltipTrigger asChild>{link}</TooltipTrigger>
                        <TooltipContent side="right">{label}</TooltipContent>
                      </Tooltip>
                    ) : (
                      link
                    )}
                  </li>
                );
              })}
            </ul>
          </div>
        );
      })}
    </nav>
  );
}
