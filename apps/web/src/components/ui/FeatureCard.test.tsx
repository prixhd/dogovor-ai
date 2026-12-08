// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { FileText } from "lucide-react";
import { FeatureCard, FeatureGrid } from "./FeatureCard";

describe("FeatureCard", () => {
  it("shows the icon box, the title as the given heading and the text", () => {
    render(<FeatureCard icon={<FileText />} title="Составить по шаблону" level={2}>Анкета по шагам</FeatureCard>);
    expect(screen.getByRole("heading", { level: 2, name: "Составить по шаблону" })).toBeInTheDocument();
    expect(screen.getByText("Анкета по шагам")).toBeInTheDocument();
  });

  it("is a link with the test id when it has an href", () => {
    render(<FeatureCard icon={<FileText />} title="Каталог" href="/catalog" data-testid="entry-templates">Текст</FeatureCard>);
    const link = screen.getByRole("link", { name: /Каталог/ });
    expect(link).toHaveAttribute("href", "/catalog");
    expect(link).toHaveAttribute("data-testid", "entry-templates");
  });

  it("renders as a list item inside a list grid", () => {
    render(<FeatureGrid as="ol"><FeatureCard as="li" icon={<FileText />} title="Шаг">Текст</FeatureCard></FeatureGrid>);
    expect(screen.getByRole("list").tagName).toBe("OL");
    expect(screen.getByRole("listitem")).toHaveTextContent("Шаг");
  });

  afterEach(() => vi.useRealTimers());

  // /simplify 08.12: the card is a server component; the grid moves the
  // spotlight for a mouse, once per frame.
  const spotlit = (pointerType: string) => {
    vi.useFakeTimers();
    const { container } = render(<FeatureGrid><FeatureCard icon={<FileText />} title="Т">Текст</FeatureCard></FeatureGrid>);
    const card = container.querySelector<HTMLElement>("[data-slot=feature-card]")!;
    card.getBoundingClientRect = () => ({ left: 10, top: 20 }) as DOMRect;
    fireEvent.pointerMove(card.querySelector("h3")!, { clientX: 50, clientY: 70, pointerType });
    vi.advanceTimersByTime(20);
    return card;
  };

  it("moves the spotlight to a mouse pointer", () => {
    const card = spotlit("mouse");
    expect(card.style.getPropertyValue("--mx")).toBe("40px");
    expect(card.style.getPropertyValue("--my")).toBe("50px");
  });

  it("leaves the spotlight alone for a finger", () => {
    expect(spotlit("touch").style.getPropertyValue("--mx")).toBe("");
  });

  it("names a card link by its title and describes it by the text", () => {
    render(<FeatureCard icon={<FileText />} title="Каталог" href="/catalog">Шаблоны договоров</FeatureCard>);
    const link = screen.getByRole("link", { name: "Каталог" });
    expect(link).toHaveAccessibleDescription("Шаблоны договоров");
  });

  it("keeps the heading out of inline elements (valid HTML)", () => {
    render(<FeatureCard icon={<FileText />} title="Шаг">Текст</FeatureCard>);
    expect(screen.getByRole("heading").parentElement!.tagName).toBe("DIV");
  });
});
