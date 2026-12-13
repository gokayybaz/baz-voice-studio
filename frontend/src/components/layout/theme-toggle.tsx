"use client";

import { MoonIcon, SunIcon } from "lucide-react";
import { useTranslations } from "next-intl";
import { useTheme } from "next-themes";

import { Button } from "@/components/ui/button";
import { useMounted } from "@/hooks/use-mounted";

export function ThemeToggle() {
  const t = useTranslations("shell");
  const { resolvedTheme, setTheme } = useTheme();
  // Kayıtlı tema yalnızca istemcide bilinir: hidrasyon bitene kadar sunucuyla aynı
  // (varsayılan koyu) düğme çizilir, ardından gerçek temaya geçilir.
  const mounted = useMounted();
  const isDark = !mounted || resolvedTheme !== "light";
  const label = isDark ? t("themeToLight") : t("themeToDark");

  return (
    <Button
      variant="ghost"
      size="icon"
      onClick={() => setTheme(isDark ? "light" : "dark")}
      aria-label={label}
      title={label}
    >
      {isDark ? <SunIcon aria-hidden="true" /> : <MoonIcon aria-hidden="true" />}
    </Button>
  );
}
