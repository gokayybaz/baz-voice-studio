"use client";

import { InboxIcon, MoonIcon, PlusIcon, SunIcon } from "lucide-react";
import { motion } from "motion/react";
import { useTheme } from "next-themes";
import { useState } from "react";
import { toast } from "sonner";

import { Metric } from "@/components/data/metric";
import { EmptyState } from "@/components/feedback/empty-state";
import { ErrorState } from "@/components/feedback/error-state";
import { StatusBadge } from "@/components/feedback/status-badge";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Progress } from "@/components/ui/progress";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useMounted } from "@/hooks/use-mounted";
import { listItemVariants, listVariants } from "@/lib/design/motion";

const colorTokens = [
  ["background", "Zemin"],
  ["card", "Yüzey"],
  ["popover", "Yükseltilmiş yüzey"],
  ["border", "Kenarlık"],
  ["primary", "Birincil"],
  ["highlight", "İkincil vurgu"],
  ["success", "Başarılı"],
  ["warning", "Uyarı"],
  ["destructive", "Tehlike"],
  ["muted-foreground", "İkincil metin"],
] as const;

const typeScale = [
  ["text-3xl", "32"],
  ["text-2xl", "24"],
  ["text-xl", "20"],
  ["text-base", "16"],
  ["text-sm", "14 · gövde"],
  ["text-ui", "13"],
  ["text-xs", "12"],
] as const;

function Section({
  id,
  title,
  children,
}: {
  id: string;
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section aria-labelledby={id} className="space-y-4">
      <h2 id={id} className="text-xl">
        {title}
      </h2>
      {children}
    </section>
  );
}

export function DesignShowcase() {
  const { resolvedTheme, setTheme } = useTheme();
  const [retrying, setRetrying] = useState(false);
  const mounted = useMounted();
  const isDark = !mounted || resolvedTheme !== "light";

  return (
    <main className="mx-auto w-full max-w-5xl space-y-12 px-6 py-12">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="space-y-2">
          <Badge variant="neutral">Geliştirici sayfası</Badge>
          <h1 className="text-3xl">Design System</h1>
          <p className="max-w-2xl text-muted-foreground">
            BAZ Voice Studio arayüzünün token&apos;ları ve temel bileşenleri. Bu sayfadaki değerler
            örnektir; gerçek bir ölçüm veya servis durumu göstermez.
          </p>
        </div>
        <Button variant="outline" onClick={() => setTheme(isDark ? "light" : "dark")}>
          {isDark ? <SunIcon aria-hidden="true" /> : <MoonIcon aria-hidden="true" />}
          {isDark ? "Açık tema" : "Koyu tema"}
        </Button>
      </header>

      <Section id="colors" title="Renkler">
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-5">
          {colorTokens.map(([token, label]) => (
            <li key={token} className="space-y-2">
              <div className="h-14 rounded-lg border" style={{ background: `var(--${token})` }} />
              <div>
                <p className="text-ui font-medium">{label}</p>
                <code className="text-xs text-muted-foreground">--{token}</code>
              </div>
            </li>
          ))}
        </ul>
        <p className="text-xs text-muted-foreground">
          Her metin/zemin çifti WCAG AA (4.5:1) için otomatik test edilir:{" "}
          <code>src/lib/design/contrast.test.ts</code>
        </p>
      </Section>

      <Section id="type" title="Tipografi">
        <div className="space-y-3">
          {typeScale.map(([cls, size]) => (
            <div key={cls} className="flex items-baseline gap-4">
              <code className="w-24 shrink-0 text-xs text-muted-foreground">{size}</code>
              <p className={cls}>Sesiniz, stüdyonuz — çğıöşü ÇĞİÖŞÜ</p>
            </div>
          ))}
          <div className="flex items-baseline gap-4">
            <code className="w-24 shrink-0 text-xs text-muted-foreground">mono</code>
            <p className="font-mono">model_id: xtts-v2 · sha256: 9f2c…e41a · 0123456789</p>
          </div>
        </div>
      </Section>

      <Section id="buttons" title="Düğmeler ve rozetler">
        <div className="flex flex-wrap gap-3">
          <Button>
            <PlusIcon aria-hidden="true" />
            Birincil
          </Button>
          <Button variant="secondary">İkincil</Button>
          <Button variant="outline">Çerçeveli</Button>
          <Button variant="ghost">Hayalet</Button>
          <Button variant="destructive">Sil</Button>
          <Button disabled>Devre dışı</Button>
        </div>
        <div className="flex flex-wrap gap-2">
          <StatusBadge status="ok" />
          <StatusBadge status="degraded" />
          <StatusBadge status="down" />
          <StatusBadge status="unknown" />
          <Badge>Varsayılan</Badge>
          <Badge variant="info">MPS</Badge>
        </div>
      </Section>

      <Section id="forms" title="Form öğeleri">
        <Card>
          <CardContent className="grid gap-6 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="demo-name">Ses adı</Label>
              <Input id="demo-name" placeholder="ör. Anlatıcı — sıcak" />
            </div>
            <div className="space-y-2">
              <Label htmlFor="demo-invalid">Hatalı alan</Label>
              <Input
                id="demo-invalid"
                aria-invalid="true"
                aria-describedby="demo-invalid-msg"
                defaultValue="ab"
              />
              <p id="demo-invalid-msg" className="text-xs text-destructive">
                En az 3 karakter girin.
              </p>
            </div>
            <div className="flex items-center gap-3">
              <Switch id="demo-cloud" />
              <Label htmlFor="demo-cloud">Cloud entegrasyonları (varsayılan kapalı)</Label>
            </div>
          </CardContent>
        </Card>
      </Section>

      <Section id="cards" title="Kartlar ve metrikler">
        <motion.div
          className="grid gap-4 sm:grid-cols-3"
          variants={listVariants}
          initial="initial"
          animate="animate"
        >
          {[
            { label: "Örnek gecikme", value: 192, unit: "ms" },
            { label: "Örnek bellek", value: "14.2", unit: "GB" },
            { label: "GPU kullanımı", value: null, reason: "Bu platform değeri sağlamıyor" },
          ].map((m) => (
            <motion.div key={m.label} variants={listItemVariants}>
              <Card className="h-full">
                <CardContent>
                  <Metric
                    label={m.label}
                    value={m.value}
                    unit={m.unit}
                    unavailableReason={m.reason}
                  />
                </CardContent>
              </Card>
            </motion.div>
          ))}
        </motion.div>
        <Card>
          <CardHeader>
            <CardTitle>İlerleme</CardTitle>
            <CardDescription>Uzun süren işler için (ör. model indirme).</CardDescription>
          </CardHeader>
          <CardContent>
            <Progress value={42} aria-label="Örnek ilerleme" />
          </CardContent>
        </Card>
      </Section>

      <Section id="states" title="Ekran durumları">
        <Tabs defaultValue="loading">
          <TabsList>
            <TabsTrigger value="loading">Yükleniyor</TabsTrigger>
            <TabsTrigger value="empty">Boş</TabsTrigger>
            <TabsTrigger value="error">Hata</TabsTrigger>
          </TabsList>
          <TabsContent value="loading" className="space-y-3 pt-2" aria-busy="true">
            <Skeleton className="h-5 w-1/3" />
            <Skeleton className="h-20 w-full" />
            <Skeleton className="h-20 w-full" />
          </TabsContent>
          <TabsContent value="empty" className="pt-2">
            <EmptyState
              icon={InboxIcon}
              title="Henüz ses yok"
              description="Bir ses klonlayın veya kütüphaneye kayıt ekleyin."
              action={<Button size="sm">Ses ekle</Button>}
            />
          </TabsContent>
          <TabsContent value="error" className="pt-2">
            <ErrorState
              message="API'ye ulaşılamadı. Sunucunun çalıştığından emin olun."
              requestId="örnek-istek-kimliği"
              retrying={retrying}
              onRetry={() => {
                setRetrying(true);
                setTimeout(() => setRetrying(false), 1200);
              }}
            />
          </TabsContent>
        </Tabs>
      </Section>

      <Section id="overlays" title="Katmanlar">
        <div className="flex flex-wrap gap-3">
          <Dialog>
            <DialogTrigger asChild>
              <Button variant="outline">İletişim kutusu</Button>
            </DialogTrigger>
            <DialogContent>
              <DialogHeader>
                <DialogTitle>Sesi sil</DialogTitle>
                <DialogDescription>
                  Bu işlem geri alınamaz. Ses profili ve örnekleri silinir.
                </DialogDescription>
              </DialogHeader>
              <DialogFooter>
                <DialogClose asChild>
                  <Button variant="outline">Vazgeç</Button>
                </DialogClose>
                <DialogClose asChild>
                  <Button variant="destructive">Sil</Button>
                </DialogClose>
              </DialogFooter>
            </DialogContent>
          </Dialog>
          <Tooltip>
            <TooltipTrigger asChild>
              <Button variant="outline">İpucu</Button>
            </TooltipTrigger>
            <TooltipContent>Kısa açıklama</TooltipContent>
          </Tooltip>
          <Button
            variant="outline"
            onClick={() => toast.success("Örnek bildirim", { description: "İşlem tamamlandı." })}
          >
            Bildirim
          </Button>
        </div>
      </Section>

      <Separator />
      <p className="text-xs text-muted-foreground">
        Hareket: sistemde &quot;hareketi azalt&quot; açıksa tüm animasyonlar anlık olur.
      </p>
    </main>
  );
}
