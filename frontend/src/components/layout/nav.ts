import {
  AudioLinesIcon,
  AudioWaveformIcon,
  BoxesIcon,
  CompassIcon,
  CpuIcon,
  FolderIcon,
  GaugeIcon,
  HistoryIcon,
  LayoutDashboardIcon,
  LibraryIcon,
  ListChecksIcon,
  type LucideIcon,
  MicIcon,
  PlugIcon,
  RepeatIcon,
  ScissorsIcon,
  SettingsIcon,
  SlidersHorizontalIcon,
  SparklesIcon,
  SpeechIcon,
} from "lucide-react";

/** Sayfa anahtarı: `pages.<key>` çeviri anahtarlarıyla birebir eşleşir. */
export type PageKey =
  | "overview"
  | "projects"
  | "projectDetail"
  | "history"
  | "voiceClone"
  | "tts"
  | "voices"
  | "voiceDetail"
  | "voiceConversion"
  | "audioEditor"
  | "stt"
  | "enhance"
  | "analysis"
  | "modelsExplore"
  | "modelsInstalled"
  | "modelsManager"
  | "benchmarks"
  | "hardware"
  | "jobs"
  | "api"
  | "settings";

export type NavGroupKey = "workspace" | "studio" | "tools" | "models" | "system";

export interface PageInfo {
  /** Sayfanın geliştirileceği faz (docs/architecture/frontend.md §5). */
  phase: number;
  /** Fazı belli bir spike'a bağlıysa. */
  spike?: string;
}

/** Geliştirilmekte olan faz. Fazı bundan büyük olan sayfalar yer tutucudur. */
export const ACTIVE_PHASE = 1;

/** Sayfa çalışıyor mu: fazı gelmiş ve bekleyen spike'ı yok. */
export function isPageReady(key: PageKey): boolean {
  const { phase, spike } = pages[key];
  return phase <= ACTIVE_PHASE && !spike;
}

/** Tüm sayfalar ve hangi fazda geliştirilecekleri — tek doğruluk kaynağı. */
export const pages: Record<PageKey, PageInfo> = {
  overview: { phase: 1 },
  projects: { phase: 4 },
  projectDetail: { phase: 4 },
  history: { phase: 4 },
  voiceClone: { phase: 3 },
  tts: { phase: 4 },
  voices: { phase: 3 },
  voiceDetail: { phase: 3 },
  voiceConversion: { phase: 5 },
  audioEditor: { phase: 5 },
  stt: { phase: 5 },
  enhance: { phase: 5 },
  analysis: { phase: 5 },
  modelsExplore: { phase: 2 },
  modelsInstalled: { phase: 2 },
  modelsManager: { phase: 2 },
  benchmarks: { phase: 6 },
  hardware: { phase: 1 },
  jobs: { phase: 2 },
  api: { phase: 7 },
  settings: { phase: 2 },
};

export interface NavItem {
  key: PageKey;
  href: string;
  icon: LucideIcon;
}

export interface NavGroup {
  key: NavGroupKey;
  items: NavItem[];
}

/** Kenar çubuğu. Detay sayfaları (`/voices/[id]` vb.) burada yer almaz. */
export const navGroups: NavGroup[] = [
  {
    key: "workspace",
    items: [
      { key: "overview", href: "/", icon: LayoutDashboardIcon },
      { key: "projects", href: "/projects", icon: FolderIcon },
      { key: "history", href: "/history", icon: HistoryIcon },
    ],
  },
  {
    key: "studio",
    items: [
      { key: "voiceClone", href: "/voices/new", icon: MicIcon },
      { key: "tts", href: "/tts", icon: SpeechIcon },
      { key: "voices", href: "/voices", icon: LibraryIcon },
      { key: "voiceConversion", href: "/voice-conversion", icon: RepeatIcon },
    ],
  },
  {
    key: "tools",
    items: [
      { key: "audioEditor", href: "/audio/editor", icon: ScissorsIcon },
      { key: "stt", href: "/stt", icon: AudioLinesIcon },
      { key: "enhance", href: "/audio/enhance", icon: SparklesIcon },
      { key: "analysis", href: "/audio/analysis", icon: AudioWaveformIcon },
    ],
  },
  {
    key: "models",
    items: [
      { key: "modelsExplore", href: "/models/explore", icon: CompassIcon },
      { key: "modelsInstalled", href: "/models/installed", icon: BoxesIcon },
      { key: "modelsManager", href: "/models/manager", icon: SlidersHorizontalIcon },
      { key: "benchmarks", href: "/benchmarks", icon: GaugeIcon },
    ],
  },
  {
    key: "system",
    items: [
      { key: "hardware", href: "/system/hardware", icon: CpuIcon },
      { key: "jobs", href: "/system/jobs", icon: ListChecksIcon },
      { key: "api", href: "/system/api", icon: PlugIcon },
      { key: "settings", href: "/settings", icon: SettingsIcon },
    ],
  },
];

export const navItems: NavItem[] = navGroups.flatMap((g) => g.items);

/**
 * Bir yol için etkin menü öğesi: en uzun eşleşen önek kazanır.
 * `/voices/new` → Ses Klonlama, `/voices/abc` → Ses Kütüphanesi, `/` yalnızca tam eşleşmede.
 */
export function findActiveItem(pathname: string): NavItem | undefined {
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, "") : pathname;
  let best: NavItem | undefined;
  for (const item of navItems) {
    const matches =
      item.href === "/" ? path === "/" : path === item.href || path.startsWith(`${item.href}/`);
    if (matches && (!best || item.href.length > best.href.length)) best = item;
  }
  return best;
}
