"use client";

import { PanelLeftCloseIcon, PanelLeftOpenIcon } from "lucide-react";
import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { cn } from "@/lib/utils";
import { SidebarStatus } from "@/features/system/sidebar-status";
import { useUiStore } from "@/stores/ui";

import { Brand } from "./brand";
import { SidebarNav } from "./sidebar-nav";

const version = process.env.BAZ_APP_VERSION ?? "0.0.0";

/** Masaüstü (≥ 1024 px) kenar çubuğu: genişlik 240 px, daraltılmış 64 px. */
export function DesktopSidebar() {
  const t = useTranslations("shell");
  const collapsed = useUiStore((s) => s.sidebarCollapsed);
  const toggle = useUiStore((s) => s.toggleSidebar);

  return (
    <aside
      data-collapsed={collapsed}
      className={cn(
        "sticky top-0 hidden h-dvh shrink-0 flex-col border-r border-sidebar-border bg-sidebar transition-[width] duration-(--duration-panel) ease-(--ease-standard) lg:flex",
        collapsed ? "w-16" : "w-60",
      )}
    >
      <div className={cn("flex h-14 items-center px-3", collapsed && "justify-center px-2")}>
        <Brand collapsed={collapsed} />
      </div>
      <div className={cn("flex-1 overflow-y-auto py-2", collapsed ? "px-2" : "px-3")}>
        <SidebarNav collapsed={collapsed} />
      </div>
      <div className={cn("border-t border-sidebar-border pt-2", collapsed ? "px-2" : "px-3")}>
        <SidebarStatus collapsed={collapsed} />
      </div>
      <div
        className={cn(
          "flex items-center gap-2 p-3 pt-1",
          collapsed ? "flex-col" : "justify-between",
        )}
      >
        <p className={cn("font-mono text-xs text-muted-foreground", collapsed && "sr-only")}>
          {t("version", { version })}
        </p>
        <Button
          variant="ghost"
          size="icon"
          className="size-8"
          onClick={toggle}
          aria-label={collapsed ? t("expandSidebar") : t("collapseSidebar")}
          aria-expanded={!collapsed}
        >
          {collapsed ? (
            <PanelLeftOpenIcon aria-hidden="true" />
          ) : (
            <PanelLeftCloseIcon aria-hidden="true" />
          )}
        </Button>
      </div>
    </aside>
  );
}

/** Mobil / tablet (< 1024 px): soldan açılan çekmece. */
export function MobileSidebar() {
  const t = useTranslations();
  const open = useUiStore((s) => s.mobileNavOpen);
  const setOpen = useUiStore((s) => s.setMobileNavOpen);

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetContent side="left" className="w-72 gap-0 bg-sidebar p-0" closeLabel={t("shell.close")}>
        <SheetHeader className="h-14 justify-center px-3 py-0">
          <SheetTitle asChild>
            <div>
              <Brand />
            </div>
          </SheetTitle>
          <SheetDescription className="sr-only">{t("nav.label")}</SheetDescription>
        </SheetHeader>
        <div className="flex-1 overflow-y-auto px-3 py-2">
          <SidebarNav onNavigate={() => setOpen(false)} />
        </div>
        <div className="border-t border-sidebar-border px-3 pt-2">
          <SidebarStatus />
        </div>
        <p className="p-3 pt-1 font-mono text-xs text-muted-foreground">
          {t("shell.version", { version })}
        </p>
      </SheetContent>
    </Sheet>
  );
}
