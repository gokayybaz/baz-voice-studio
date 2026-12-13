import { AppShell } from "@/components/layout/app-shell";

export default function StudioLayout({ children }: LayoutProps<"/[locale]">) {
  return <AppShell>{children}</AppShell>;
}
