import { notFound } from "next/navigation";

/** Tanımsız her adres, kabuk içindeki yerelleştirilmiş 404 sayfasını gösterir. */
export default function CatchAll() {
  notFound();
}
