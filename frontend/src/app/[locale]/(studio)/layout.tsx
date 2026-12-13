import { AppShell } from "@/components/layout/app-shell";
import { EventStreamProvider } from "@/features/system/event-stream";

export default function StudioLayout({ children }: LayoutProps<"/[locale]">) {
  return (
    // Tek SSE bağlantısı: kenar çubuğu durumu ve izleme sayfaları aynı akışı paylaşır.
    <EventStreamProvider>
      <AppShell>{children}</AppShell>
    </EventStreamProvider>
  );
}
