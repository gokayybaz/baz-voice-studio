import { render, screen } from "@testing-library/react";

import HomePage from "./page";

describe("HomePage", () => {
  it("ürün adını ve sloganı gösterir", () => {
    render(<HomePage />);

    expect(screen.getByRole("heading", { level: 1, name: "BAZ Voice Studio" })).toBeInTheDocument();
    expect(screen.getByText("Your Voice. Your Studio. Your AI.")).toBeInTheDocument();
  });

  it("üç temel ilkeyi listeler", () => {
    render(<HomePage />);

    const principles = screen.getAllByRole("heading", { level: 3 }).map((h) => h.textContent);
    expect(principles).toEqual(["Local First", "Privacy First", "Modular AI"]);
  });

  it("geliştirme durumunu açıkça belirtir", () => {
    render(<HomePage />);

    expect(screen.getByText(/geliştirme aşamasında/i)).toBeInTheDocument();
  });
});
