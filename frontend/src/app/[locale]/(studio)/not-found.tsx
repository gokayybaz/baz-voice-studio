import { FileQuestionIcon } from "lucide-react";
import { useTranslations } from "next-intl";

import { EmptyState } from "@/components/feedback/empty-state";
import { Button } from "@/components/ui/button";
import { Link } from "@/i18n/navigation";

export default function NotFound() {
  const t = useTranslations("notFound");
  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-6 px-6 py-8">
      <h1 className="text-2xl">{t("title")}</h1>
      <EmptyState
        icon={FileQuestionIcon}
        title={t("title")}
        description={t("description")}
        action={
          <Button asChild size="sm">
            <Link href="/">{t("back")}</Link>
          </Button>
        }
      />
    </div>
  );
}
