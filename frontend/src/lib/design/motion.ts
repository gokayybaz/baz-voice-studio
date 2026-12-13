/**
 * Hareket presetleri — docs/architecture/frontend.md §3 "Hareket".
 *
 * Yalnızca `transform` ve `opacity` canlandırılır. Kullanıcı "hareketi azalt"
 * tercihini açtıysa MotionProvider (reducedMotion="user") bu hareketleri kapatır;
 * CSS geçişleri de globals.css'teki medya sorgusuyla anlık olur.
 */
import type { Transition, Variants } from "motion/react";

/** cubic-bezier(0.2, 0, 0, 1) — panel ve sidebar hareketleri. */
export const EASE_STANDARD = [0.2, 0, 0, 1] as const;

export const durations = {
  /** Hover / basma */
  fast: 0.12,
  /** Panel / sidebar */
  panel: 0.2,
  /** Sayfa geçişi */
  page: 0.18,
  /** Modal giriş / çıkış */
  modalIn: 0.22,
  modalOut: 0.16,
} as const;

export const transitions = {
  fast: { duration: durations.fast, ease: "easeOut" },
  panel: { duration: durations.panel, ease: EASE_STANDARD },
  page: { duration: durations.page, ease: EASE_STANDARD },
  /** Düşük sekmeli yay; süre görsel olarak ~220 ms. */
  modal: { type: "spring", duration: durations.modalIn, bounce: 0.12 },
} as const satisfies Record<string, Transition>;

/** Sayfa geçişi: 180 ms opaklık + 4 px dikey kayma. */
export const pageVariants = {
  initial: { opacity: 0, y: 4 },
  animate: { opacity: 1, y: 0, transition: transitions.page },
  exit: { opacity: 0, y: -4, transition: { duration: durations.page * 0.75, ease: EASE_STANDARD } },
} as const satisfies Variants;

/** Modal / dialog içeriği. */
export const modalVariants = {
  initial: { opacity: 0, scale: 0.97 },
  animate: { opacity: 1, scale: 1, transition: transitions.modal },
  exit: { opacity: 0, scale: 0.98, transition: { duration: durations.modalOut, ease: "easeIn" } },
} as const satisfies Variants;

/** Liste öğelerinin sırayla belirmesi (ör. kartlar). */
export const listVariants = {
  animate: { transition: { staggerChildren: 0.03 } },
} as const satisfies Variants;

export const listItemVariants = {
  initial: { opacity: 0, y: 4 },
  animate: { opacity: 1, y: 0, transition: transitions.page },
} as const satisfies Variants;
