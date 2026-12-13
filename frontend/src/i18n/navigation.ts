import { createNavigation } from "next-intl/navigation";

import { routing } from "./routing";

/** Dil önekini otomatik ekleyen Link, router ve pathname yardımcıları. */
export const { Link, redirect, usePathname, useRouter, getPathname } = createNavigation(routing);
