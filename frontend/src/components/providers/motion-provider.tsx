"use client";

import { MotionConfig } from "motion/react";
import type { ReactNode } from "react";

/** İşletim sisteminin "hareketi azalt" tercihine uyar: animasyonlar anlık olur. */
export function MotionProvider({ children }: { children: ReactNode }) {
  return <MotionConfig reducedMotion="user">{children}</MotionConfig>;
}
