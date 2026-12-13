import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";

import { Welcome } from "@/features/overview/welcome";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("pages");
  return { title: t("overview.title") };
}

export default function OverviewPage() {
  return <Welcome />;
}
