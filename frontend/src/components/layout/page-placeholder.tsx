import { ConstructionIcon } from "lucide-react";
import type { Metadata } from "next";
import { useTranslations } from "next-intl";
import { getTranslations } from "next-intl/server";

import { EmptyState } from "@/components/feedback/empty-state";
import { Badge } from "@/components/ui/badge";

import { type PageKey, pages } from "./nav";
import { PageHeader } from "./page-header";

/**
 * Fazı gelmemiş sayfa: başlık, ne geleceği ve hangi fazda geleceği. Sahte veri
 * veya işlevsiz düğme içermez (docs/architecture/frontend.md §5).
 */
export function PagePlaceholder({ page }: { page: PageKey }) {
  const t = useTranslations();
  const { phase, spike } = pages[page];
  const phaseLabel = t("placeholder.phase", { phase });

  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-8 px-6 py-8">
      <PageHeader title={t(`pages.${page}.title`)} description={t(`pages.${page}.description`)} />
      <EmptyState
        icon={ConstructionIcon}
        title={t("placeholder.title", {
          phase: spike ? t("placeholder.spike", { spike }) : phaseLabel,
        })}
        description={t("placeholder.note")}
        action={
          <Badge variant="warning" data-testid="phase-badge">
            {t("placeholder.badge")} · {phaseLabel}
          </Badge>
        }
      />
    </div>
  );
}

/** Yer tutucu bir route dosyası için `default` ve `generateMetadata` üretir. */
export function placeholderRoute(page: PageKey) {
  function Page() {
    return <PagePlaceholder page={page} />;
  }
  // Dil kök segmentten okunur; adres parametresine (ör. [id]) dokunulmaz, böylece
  // detay sayfalarının başlığı da önceden üretilebilir.
  async function generateMetadata(): Promise<Metadata> {
    const t = await getTranslations("pages");
    return { title: t(`${page}.title`) };
  }
  return { Page, generateMetadata };
}
