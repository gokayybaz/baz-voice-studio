import type { Metadata } from "next";

import { DesignShowcase } from "./showcase";

export const metadata: Metadata = { title: "Design System" };

export default function DesignPage() {
  return <DesignShowcase />;
}
