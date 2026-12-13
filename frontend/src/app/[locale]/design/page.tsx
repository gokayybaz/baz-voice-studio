import type { Metadata } from "next";

import { DesignShowcase } from "./showcase";

export const metadata: Metadata = { title: "Design System" };

/** Geliştirici sayfası: kabuk dışında, metinleri Türkçe (çevrilmez). */
export default function DesignPage() {
  return <DesignShowcase />;
}
