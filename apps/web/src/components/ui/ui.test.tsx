// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { Button } from "./Button";
import { Input, Textarea, Toggle } from "./Field";
import { Modal } from "./Modal";

describe("Input", () => {
  it("links the label, the hint and the error to the control", () => {
    const { rerender } = render(<Input label="Почта" hint="Латиницей" />);
    const box = screen.getByLabelText("Почта");
    expect(box).toHaveAccessibleDescription("Латиницей");
    expect(box).not.toHaveAttribute("aria-invalid");
    rerender(<Input label="Почта" hint="Латиницей" error="Неверный адрес" />);
    // The error replaces the hint and marks the field invalid.
    expect(box).toHaveAccessibleDescription("Неверный адрес");
    expect(box).toHaveAttribute("aria-invalid", "true");
  });

  it("marks a required field with an asterisk", () => {
    render(<Input label="ФИО" required />);
    expect(screen.getByLabelText(/ФИО/)).toBeRequired();
    expect(screen.getByText("*")).toBeInTheDocument();
  });

  // maxLength boundary: max-1 and max are typed in full, max+1 is cut.
  it.each([
    [4, 4],
    [5, 5],
    [6, 5],
  ])("with maxLength=5 typing %i characters keeps %i", async (typed, kept) => {
    render(<Input label="Код" maxLength={5} />);
    const box = screen.getByLabelText("Код");
    await userEvent.type(box, "1".repeat(typed));
    expect(box).toHaveValue("1".repeat(kept));
  });

  it("textarea keeps line breaks", async () => {
    render(<Textarea label="Условия" />);
    const box = screen.getByLabelText("Условия");
    await userEvent.type(box, "а{Enter}б");
    expect(box).toHaveValue("а\nб");
  });
});

describe("Button", () => {
  it("is disabled and busy while loading, and does not fire clicks", async () => {
    const onClick = vi.fn();
    const { rerender } = render(<Button onClick={onClick} loading>Отправить</Button>);
    const b = screen.getByRole("button", { name: "Отправить" });
    expect(b).toBeDisabled();
    expect(b).toHaveAttribute("aria-busy", "true");
    await userEvent.click(b);
    expect(onClick).not.toHaveBeenCalled();
    rerender(<Button onClick={onClick}>Отправить</Button>);
    await userEvent.click(b);
    expect(onClick).toHaveBeenCalledTimes(1);
  });
});

describe("Toggle", () => {
  function Host() {
    const [on, setOn] = useState(false);
    return <Toggle checked={on} onChange={setOn} label="Испытательный срок" />;
  }

  it("switches on click and with the keyboard", async () => {
    render(<Host />);
    const sw = screen.getByRole("switch");
    expect(sw).toHaveAttribute("aria-checked", "false");
    await userEvent.click(sw);
    expect(sw).toHaveAttribute("aria-checked", "true");
    sw.focus();
    await userEvent.keyboard(" ");
    expect(sw).toHaveAttribute("aria-checked", "false");
    await userEvent.keyboard("{Enter}");
    expect(sw).toHaveAttribute("aria-checked", "true");
  });

  it("switches when the label text is clicked", async () => {
    render(<Host />);
    await userEvent.click(screen.getByText("Испытательный срок"));
    expect(screen.getByRole("switch")).toHaveAttribute("aria-checked", "true");
  });
});

describe("Modal", () => {
  function Host({ onClose = () => {} }: { onClose?: () => void }) {
    const [open, setOpen] = useState(false);
    return (
      <>
        <button onClick={() => setOpen(true)}>Открыть</button>
        <Modal
          open={open}
          onClose={() => {
            onClose();
            setOpen(false);
          }}
          title="Карточка стороны"
        >
          <p>Содержимое</p>
        </Modal>
      </>
    );
  }
  const dialog = () => document.querySelector("dialog")!;

  it("opens and closes with the close button", async () => {
    const onClose = vi.fn();
    render(<Host onClose={onClose} />);
    expect(dialog()).not.toHaveAttribute("open");
    await userEvent.click(screen.getByText("Открыть"));
    expect(dialog()).toHaveAttribute("open");
    expect(dialog()).toHaveAccessibleName("Карточка стороны");
    await userEvent.click(screen.getByRole("button", { name: "Закрыть", hidden: true }));
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(dialog()).not.toHaveAttribute("open");
  });

  it("closes on a click on the backdrop, not on the content", async () => {
    const onClose = vi.fn();
    render(<Host onClose={onClose} />);
    await userEvent.click(screen.getByText("Открыть"));
    await userEvent.click(screen.getByText("Содержимое"));
    expect(onClose).not.toHaveBeenCalled();
    // A click on the <dialog> itself is a click on the backdrop.
    await userEvent.click(dialog());
    // Was a finding: the click reported, then the native close event again.
    expect(onClose).toHaveBeenCalledTimes(1);
    expect(dialog()).not.toHaveAttribute("open");
  });

  it("a parent closing it (open=false) reports once too", async () => {
    function Parent({ onClose }: { onClose: () => void }) {
      const [open, setOpen] = useState(true);
      return (
        <>
          <button onClick={() => setOpen(false)}>Готово</button>
          <Modal open={open} onClose={onClose} title="Окно">
            <p>Текст</p>
          </Modal>
        </>
      );
    }
    const onClose = vi.fn();
    render(<Parent onClose={onClose} />);
    expect(dialog()).toHaveAttribute("open");
    await userEvent.click(screen.getByRole("button", { name: "Готово", hidden: true }));
    expect(dialog()).not.toHaveAttribute("open");
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("Escape: the browser fires close on the dialog, and the modal reports it", async () => {
    // jsdom does not implement Escape on <dialog>: the e2e suite checks the
    // real key; here we check the wiring from the native close event.
    const onClose = vi.fn();
    render(<Host onClose={onClose} />);
    await userEvent.click(screen.getByText("Открыть"));
    dialog().close();
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
