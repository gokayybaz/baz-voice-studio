"use client";

import { useTranslations } from "next-intl";
import { type ReactNode, useEffect } from "react";

import { useUiStore } from "@/stores/ui";

import { InspectorSlot } from "./inspector";
import { DesktopSidebar, MobileSidebar } from "./sidebar";
import { Topbar } from "./topbar";

export const MAIN_CONTENT_ID = "main-content";

/**
 * Uygulama düzeni: kenar çubuğu · (üst çubuk + çalışma alanı) · sağ panel.
 * < 1024 px'te kenar çubuğu çekmeceye, sağ panel tam ekran çekmeceye dönüşür.
 */
export function AppShell({ children }: { children: ReactNode }) {
  const t = useTranslations("shell");

  // Kalıcı tercihler (daraltılmış kenar çubuğu) mount sonrası yüklenir.
  useEffect(() => {
    void useUiStore.persist.rehydrate();
  }, []);

  return (
    <div className="flex min-h-dvh w-full">
      <a
        href={`#${MAIN_CONTENT_ID}`}
        className="sr-only z-50 rounded-md bg-primary px-3 py-2 text-primary-foreground focus:not-sr-only focus:fixed focus:top-2 focus:left-2"
      >
        {t("skipToContent")}
      </a>
      <DesktopSidebar />
      <MobileSidebar />
      <div className="flex min-w-0 flex-1 flex-col">
        <Topbar />
        <main id={MAIN_CONTENT_ID} tabIndex={-1} className="flex-1 outline-none">
          {children}
        </main>
      </div>
      <InspectorSlot />
    </div>
  );
}
