import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

import { Button } from "./button";

describe("Button", () => {
  it("tıklamayı iletir", async () => {
    const onClick = vi.fn();
    render(<Button onClick={onClick}>Kaydet</Button>);

    await userEvent.click(screen.getByRole("button", { name: "Kaydet" }));

    expect(onClick).toHaveBeenCalledOnce();
  });

  it("devre dışıyken tıklamayı iletmez", async () => {
    const onClick = vi.fn();
    render(
      <Button disabled onClick={onClick}>
        Kaydet
      </Button>,
    );

    await userEvent.click(screen.getByRole("button", { name: "Kaydet" }));

    expect(onClick).not.toHaveBeenCalled();
  });

  it("varyant ve boyutu data niteliklerine yansıtır", () => {
    render(
      <Button variant="outline" size="sm">
        İptal
      </Button>,
    );

    const button = screen.getByRole("button", { name: "İptal" });
    expect(button).toHaveAttribute("data-variant", "outline");
    expect(button).toHaveAttribute("data-size", "sm");
  });
});
