import type { Metadata } from "next";
import { useTranslations } from "next-intl";
import { getTranslations } from "next-intl/server";
import { Suspense } from "react";

import { PageHeader } from "@/components/layout/page-header";
import { ModelExplorer, ModelExplorerSkeleton } from "@/features/models/model-explorer";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("pages");
  return { title: t("modelsExplore.title") };
}

export default function ModelsExplorePage() {
  const t = useTranslations("pages.modelsExplore");
  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-6 px-6 py-8">
      <PageHeader title={t("title")} description={t("description")} />
      {/* Filtreler adresten okunur (useSearchParams): bu bölüm istemcide çizilir, başlık önceden üretilir. */}
      <Suspense fallback={<ModelExplorerSkeleton />}>
        <ModelExplorer />
      </Suspense>
    </div>
  );
}
