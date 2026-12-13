"use client";

import { XIcon } from "lucide-react";
import { useTranslations } from "next-intl";
import { type ReactNode, useEffect, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";

import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { DESKTOP_QUERY, useMediaQuery } from "@/hooks/use-media-query";
import { cn } from "@/lib/utils";
import { useUiStore } from "@/stores/ui";

export const INSPECTOR_SLOT_ID = "inspector-slot";

/** Masaüstünde sağ panelin yerleştiği alan (AppShell içinde). */
export function InspectorSlot() {
  const t = useTranslations("shell");
  const open = useUiStore((s) => s.inspectorOpen && s.inspectorMounted > 0);
  return (
    <aside
      id={INSPECTOR_SLOT_ID}
      aria-label={t("inspector")}
      data-open={open}
      className={cn(
        "sticky top-0 hidden h-dvh w-80 shrink-0 overflow-y-auto border-l bg-card",
        open && "lg:block",
      )}
    />
  );
}

function useSlot(): HTMLElement | null {
  return useSyncExternalStore(
    () => () => {},
    () => document.getElementById(INSPECTOR_SLOT_ID),
    () => null,
  );
}

/**
 * Sayfaya özel sağ panel içeriği. Sayfa bu bileşeni render ettiğinde üst çubukta
 * aç/kapat düğmesi belirir. ≥ 1024 px'te sağda sabit panel, daha dar ekranda
 * tam ekran çekmece olarak açılır.
 */
export function InspectorPanel({ title, children }: { title: string; children: ReactNode }) {
  const t = useTranslations("shell");
  const open = useUiStore((s) => s.inspectorOpen);
  const setOpen = useUiStore((s) => s.setInspectorOpen);
  const register = useUiStore((s) => s.registerInspector);
  const isDesktop = useMediaQuery(DESKTOP_QUERY);
  const slot = useSlot();

  useEffect(() => register(), [register]);

  if (isDesktop) {
    if (!open || !slot) return null;
    return createPortal(
      <div className="flex flex-col">
        <div className="flex h-14 items-center justify-between border-b px-4">
          <h2 className="text-sm">{title}</h2>
          <Button
            variant="ghost"
            size="icon"
            className="size-8"
            onClick={() => setOpen(false)}
            aria-label={t("closeInspector")}
          >
            <XIcon aria-hidden="true" />
          </Button>
        </div>
        <div className="p-4">{children}</div>
      </div>,
      slot,
    );
  }

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetContent side="right" className="w-full sm:max-w-full" closeLabel={t("closeInspector")}>
        <SheetHeader className="border-b">
          <SheetTitle>{title}</SheetTitle>
        </SheetHeader>
        <div className="overflow-y-auto px-4 pb-4">{children}</div>
      </SheetContent>
    </Sheet>
  );
}
