import { AudioLinesIcon, CpuIcon, ShieldCheckIcon } from "lucide-react";
import { useTranslations } from "next-intl";

const principles = [
  { icon: CpuIcon, title: "localTitle", description: "localDescription" },
  { icon: ShieldCheckIcon, title: "privacyTitle", description: "privacyDescription" },
  { icon: AudioLinesIcon, title: "modularTitle", description: "modularDescription" },
] as const;

/** Genel Bakış'ın geçici içeriği; pano Spike 01.11'de bunun yerini alır. */
export function Welcome() {
  const t = useTranslations();
  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-10 px-6 py-10">
      <header className="flex flex-col gap-3">
        <p className="w-fit rounded-md border px-2 py-1 font-mono text-xs text-muted-foreground">
          {t("overview.phaseBadge")}
        </p>
        <h1 className="text-3xl">{t("app.name")}</h1>
        <p className="text-base text-muted-foreground">{t("app.tagline")}</p>
      </header>

      <section aria-labelledby="principles-heading" className="flex flex-col gap-4">
        <h2 id="principles-heading" className="sr-only">
          {t("overview.principlesHeading")}
        </h2>
        <ul className="grid gap-4 sm:grid-cols-3">
          {principles.map(({ icon: Icon, title, description }) => (
            <li key={title} className="flex flex-col gap-3 rounded-lg border bg-card p-5">
              <Icon aria-hidden="true" className="size-5 text-muted-foreground" />
              <h3 className="font-medium">{t(`overview.${title}`)}</h3>
              <p className="leading-relaxed text-muted-foreground">
                {t(`overview.${description}`)}
              </p>
            </li>
          ))}
        </ul>
      </section>

      <p className="text-muted-foreground">{t("overview.dashboardNote")}</p>
    </div>
  );
}
