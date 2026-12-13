import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { InboxIcon } from "lucide-react";
import { describe, expect, it, vi } from "vitest";

import { Metric } from "@/components/data/metric";

import { EmptyState } from "./empty-state";
import { ErrorState } from "./error-state";
import { StatusBadge } from "./status-badge";

describe("StatusBadge", () => {
  it.each([
    ["ok", "Çalışıyor", "text-success"],
    ["degraded", "Kısıtlı", "text-warning"],
    ["down", "Erişilemiyor", "text-destructive"],
    ["unknown", "Bilinmiyor", "text-muted-foreground"],
  ] as const)("%s durumunu metinle ve doğru renkle gösterir", (status, label, colorClass) => {
    render(<StatusBadge status={status} />);
    const badge = screen.getByText(label);
    expect(badge).toHaveAttribute("data-status", status);
    expect(badge).toHaveClass(colorClass);
    // Simge dekoratiftir; durum metinle iletilir.
    expect(badge.querySelector("svg")).toHaveAttribute("aria-hidden", "true");
  });

  it("özel etiket kabul eder", () => {
    render(<StatusBadge status="ok" label="PostgreSQL" />);
    expect(screen.getByText("PostgreSQL")).toBeInTheDocument();
  });
});

describe("ErrorState", () => {
  it("hatayı duyurur ve tekrar dene düğmesini çalıştırır", async () => {
    const onRetry = vi.fn();
    render(<ErrorState message="API'ye ulaşılamadı." requestId="req-123" onRetry={onRetry} />);

    expect(screen.getByRole("alert")).toHaveTextContent("Bir sorun oluştu");
    expect(screen.getByText("req-123")).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Tekrar dene" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("deneme sürerken düğmeyi devre dışı bırakır", () => {
    render(<ErrorState message="x" onRetry={() => {}} retrying />);
    expect(screen.getByRole("button", { name: "Deneniyor…" })).toBeDisabled();
  });

  it("onRetry yoksa düğme göstermez", () => {
    render(<ErrorState message="x" />);
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });
});

describe("EmptyState", () => {
  it("başlık, açıklama ve eylemi gösterir", () => {
    render(
      <EmptyState
        icon={InboxIcon}
        title="Henüz ses yok"
        description="İlk sesinizi ekleyin."
        action={<button>Ekle</button>}
      />,
    );
    expect(screen.getByText("Henüz ses yok")).toBeInTheDocument();
    expect(screen.getByText("İlk sesinizi ekleyin.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Ekle" })).toBeInTheDocument();
  });
});

describe("Metric", () => {
  it("ölçülen değeri birimiyle gösterir", () => {
    render(<Metric label="Gecikme" value={192} unit="ms" />);
    expect(screen.getByText("192")).toHaveClass("font-mono");
    expect(screen.getByText("ms")).toBeInTheDocument();
  });

  it.each([null, undefined, ""])("ölçülmemiş değer için sayı uydurmaz (%s)", (value) => {
    render(
      <Metric label="GPU kullanımı" value={value} unavailableReason="macOS bu değeri sağlamıyor" />,
    );
    expect(screen.getByText(/Ölçülemiyor/)).toBeInTheDocument();
    expect(screen.getByText(/macOS bu değeri sağlamıyor/)).toHaveClass("sr-only");
  });

  it("sıfırı geçerli bir ölçüm sayar", () => {
    render(<Metric label="Kuyruk" value={0} />);
    expect(screen.getByText("0")).toBeInTheDocument();
  });
});
