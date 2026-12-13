import { AudioLines, Cpu, ShieldCheck } from "lucide-react";

const principles = [
  {
    icon: Cpu,
    title: "Local First",
    description:
      "Tüm modeller kendi bilgisayarınızda çalışır. Apple Silicon için MPS ve MLX desteği.",
  },
  {
    icon: ShieldCheck,
    title: "Privacy First",
    description:
      "Ses kayıtlarınız ve ses profilleriniz cihazınızdan çıkmaz. Cloud varsayılan olarak kapalı.",
  },
  {
    icon: AudioLines,
    title: "Modular AI",
    description:
      "Her model bağımsız bir adapter arkasında. Bir modelin sorunu platformu durdurmaz.",
  },
] as const;

export default function HomePage() {
  return (
    <main className="mx-auto flex w-full max-w-4xl flex-1 flex-col justify-center gap-12 px-6 py-16">
      <header className="flex flex-col gap-4">
        <p className="w-fit rounded-md border border-border px-2 py-1 font-mono text-xs text-muted-foreground">
          Phase 01 · Foundation — geliştirme aşamasında
        </p>
        <h1 className="text-4xl font-semibold tracking-tight sm:text-5xl">BAZ Voice Studio</h1>
        <p className="text-lg text-muted-foreground">Your Voice. Your Studio. Your AI.</p>
      </header>

      <section aria-labelledby="principles-heading" className="flex flex-col gap-4">
        <h2 id="principles-heading" className="sr-only">
          Temel ilkeler
        </h2>
        <ul className="grid gap-4 sm:grid-cols-3">
          {principles.map(({ icon: Icon, title, description }) => (
            <li
              key={title}
              className="flex flex-col gap-3 rounded-xl border border-border bg-card p-5"
            >
              <Icon aria-hidden className="size-5 text-muted-foreground" />
              <h3 className="font-medium">{title}</h3>
              <p className="text-sm leading-relaxed text-muted-foreground">{description}</p>
            </li>
          ))}
        </ul>
      </section>

      <footer className="text-sm text-muted-foreground">
        Arayüz altyapısı hazır. Uygulama kabuğu ve gezinme Spike 01.09&apos;da eklenecek.
      </footer>
    </main>
  );
}
