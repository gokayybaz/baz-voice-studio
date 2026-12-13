import type { Metadata } from "next";
// Yazı tipleri yerel dosyalardan yüklenir; build sırasında ağ erişimi gerekmez (TD-003).
// Geist: tek değişken dosya, tüm Türkçe karakterleri içerir (next/font/local).
import { GeistSans } from "geist/font/sans";
// JetBrains Mono: Türkçe karakterler latin + latin-ext alt kümelerine bölünmüştür; tarayıcı
// unicode-range ile yalnızca gerekenleri indirir.
import "@fontsource-variable/jetbrains-mono/wght.css";

import { MotionProvider } from "@/components/providers/motion-provider";
import { ThemeProvider } from "@/components/providers/theme-provider";
import { Toaster } from "@/components/ui/sonner";
import { TooltipProvider } from "@/components/ui/tooltip";

import "./globals.css";

export const metadata: Metadata = {
  title: {
    default: "BAZ Voice Studio",
    template: "%s · BAZ Voice Studio",
  },
  description: "Your Voice. Your Studio. Your AI. — Yerel AI ses prodüksiyon platformu.",
  applicationName: "BAZ Voice Studio",
  robots: { index: false, follow: false },
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    // next-themes <html> sınıfını istemcide ayarladığı için hidrasyon uyarısı bastırılır.
    <html
      lang="tr"
      className={`dark ${GeistSans.variable} h-full antialiased`}
      suppressHydrationWarning
    >
      <body className="flex min-h-full flex-col">
        <ThemeProvider>
          <MotionProvider>
            <TooltipProvider delayDuration={300}>
              {children}
              <Toaster position="bottom-right" />
            </TooltipProvider>
          </MotionProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
