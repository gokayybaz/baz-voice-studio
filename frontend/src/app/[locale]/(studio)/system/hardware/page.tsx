import type { Metadata } from "next";
import { useTranslations } from "next-intl";
import { getTranslations } from "next-intl/server";

import { PageHeader } from "@/components/layout/page-header";
import { HardwareMonitor } from "@/features/system/hardware-monitor";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("pages");
  return { title: t("hardware.title") };
}

export default function HardwarePage() {
  const t = useTranslations("pages.hardware");
  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6 px-6 py-8">
      <PageHeader title={t("title")} description={t("description")} />
      <HardwareMonitor />
    </div>
  );
}
