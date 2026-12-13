/** WCAG 2.2 göreli parlaklık ve kontrast oranı (https://www.w3.org/TR/WCAG22/#dfn-contrast-ratio). */

function channel(value: number): number {
  const c = value / 255;
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
}

export function relativeLuminance(hex: string): number {
  const match = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!match?.[1]) throw new Error(`Geçersiz renk: ${hex}`);
  const n = Number.parseInt(match[1], 16);
  return 0.2126 * channel(n >> 16) + 0.7152 * channel((n >> 8) & 255) + 0.0722 * channel(n & 255);
}

export function contrastRatio(a: string, b: string): number {
  const [hi, lo] = [relativeLuminance(a), relativeLuminance(b)].sort((x, y) => y - x) as [
    number,
    number,
  ];
  return (hi + 0.05) / (lo + 0.05);
}

/** Normal metin için AA eşiği. */
export const AA_TEXT = 4.5;
/** Kullanıcı arayüzü bileşen sınırları ve odak göstergesi için eşik (WCAG 1.4.11). */
export const AA_NON_TEXT = 3;
