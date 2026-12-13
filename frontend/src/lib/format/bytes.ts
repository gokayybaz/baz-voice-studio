/**
 * Bayt değerini okunur biçime çevirir.
 * - Bellek: ikili (1024) taban — işletim sisteminin "24 GB" dediği değer.
 * - Disk: ondalık (1000) taban — Finder/df ile aynı.
 */
export function formatBytes(
  bytes: number,
  locale: string,
  { binary = true }: { binary?: boolean } = {},
): string {
  const base = binary ? 1024 : 1000;
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = Math.max(bytes, 0);
  let unit = 0;
  while (value >= base && unit < units.length - 1) {
    value /= base;
    unit++;
  }
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: digits, minimumFractionDigits: digits }).format(value)} ${units[unit]}`;
}

export function formatPercent(value: number, locale: string): string {
  return new Intl.NumberFormat(locale, {
    maximumFractionDigits: 1,
    minimumFractionDigits: 1,
  }).format(value);
}
