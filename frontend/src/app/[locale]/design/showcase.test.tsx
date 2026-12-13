import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ThemeProvider } from "next-themes";
import { describe, expect, it } from "vitest";

import { TooltipProvider } from "@/components/ui/tooltip";

import { DesignShowcase } from "./showcase";

function renderShowcase() {
  return render(
    <ThemeProvider attribute="class" defaultTheme="dark" enableSystem={false}>
      <TooltipProvider>
        <DesignShowcase />
      </TooltipProvider>
    </ThemeProvider>,
  );
}

describe("Design System sayfası", () => {
  it("tek h1 ve tüm bölüm başlıklarını içerir", () => {
    renderShowcase();
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
    for (const name of [
      "Renkler",
      "Tipografi",
      "Düğmeler ve rozetler",
      "Form öğeleri",
      "Ekran durumları",
    ]) {
      expect(screen.getByRole("heading", { level: 2, name })).toBeInTheDocument();
    }
  });

  it("örnek değerlerin gerçek ölçüm olmadığını belirtir", () => {
    renderShowcase();
    expect(screen.getByText(/gerçek bir ölçüm veya servis durumu göstermez/)).toBeInTheDocument();
    expect(screen.getByText(/Ölçülemiyor/)).toBeInTheDocument();
  });

  it("tema düğmesi koyu ↔ açık arasında geçiş yapar", async () => {
    renderShowcase();
    await userEvent.click(await screen.findByRole("button", { name: "Açık tema" }));
    expect(document.documentElement).toHaveClass("light");
    expect(await screen.findByRole("button", { name: "Koyu tema" })).toBeInTheDocument();
  });

  it("form alanları etiketlerle ilişkilidir", () => {
    renderShowcase();
    expect(screen.getByLabelText("Ses adı")).toBeInTheDocument();
    expect(screen.getByLabelText("Hatalı alan")).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByRole("switch", { name: /Cloud/ })).not.toBeChecked();
  });

  it("iletişim kutusu açılır ve kapanır", async () => {
    renderShowcase();
    await userEvent.click(screen.getByRole("button", { name: "İletişim kutusu" }));
    expect(await screen.findByRole("dialog", { name: "Sesi sil" })).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Vazgeç" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});
