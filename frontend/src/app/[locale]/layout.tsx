import type { Metadata } from "next";
// Yazı tipleri yerel dosyalardan yüklenir; build sırasında ağ erişimi gerekmez (TD-003).
import { GeistSans } from "geist/font/sans";
import "@fontsource-variable/jetbrains-mono/wght.css";
import { notFound } from "next/navigation";
import { hasLocale, NextIntlClientProvider } from "next-intl";
import { getTranslations } from "next-intl/server";

import { MotionProvider } from "@/components/providers/motion-provider";
import { QueryProvider } from "@/components/providers/query-provider";
import { ThemeProvider } from "@/components/providers/theme-provider";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";
import { routing } from "@/i18n/routing";

import "../globals.css";

export function generateStaticParams() {
  return routing.locales.map((locale) => ({ locale }));
}

export async function generateMetadata({ params }: LayoutProps<"/[locale]">): Promise<Metadata> {
  const requested = (await params).locale;
  const locale = hasLocale(routing.locales, requested) ? requested : routing.defaultLocale;
  const t = await getTranslations({ locale, namespace: "app" });
  return {
    title: { default: t("name"), template: `%s · ${t("name")}` },
    description: `${t("tagline")} — ${t("description")}`,
    applicationName: t("name"),
    robots: { index: false, follow: false },
  };
}

export default async function LocaleLayout({ children, params }: LayoutProps<"/[locale]">) {
  const { locale } = await params;
  if (!hasLocale(routing.locales, locale)) notFound();

  return (
    // next-themes <html> sınıfını istemcide ayarladığı için hidrasyon uyarısı bastırılır.
    <html
      lang={locale}
      className={`dark ${GeistSans.variable} h-full antialiased`}
      suppressHydrationWarning
    >
      <body className="flex min-h-full flex-col">
        <NextIntlClientProvider>
          <QueryProvider>
            <ThemeProvider>
              <MotionProvider>
                <TooltipProvider delayDuration={300}>
                  {children}
                  <Toaster position="bottom-right" />
                </TooltipProvider>
              </MotionProvider>
            </ThemeProvider>
          </QueryProvider>
        </NextIntlClientProvider>
      </body>
    </html>
  );
}
