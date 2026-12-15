import type { Metadata } from "next";
import { useTranslations } from "next-intl";
import { getTranslations } from "next-intl/server";

import { PageHeader } from "@/components/layout/page-header";
import { InstalledList } from "@/features/models/installed-list";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("pages");
  return { title: t("modelsInstalled.title") };
}

export default function ModelsInstalledPage() {
  const t = useTranslations("pages.modelsInstalled");
  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-6 px-6 py-8">
      <PageHeader title={t("title")} description={t("description")} />
      <InstalledList />
    </div>
  );
}
