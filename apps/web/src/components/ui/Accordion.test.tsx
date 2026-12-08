// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "./Accordion";

function Faq() {
  return (
    <Accordion name="faq">
      <AccordionItem>
        <AccordionTrigger>Это бесплатно?</AccordionTrigger>
        <AccordionContent>Да.</AccordionContent>
      </AccordionItem>
      <AccordionItem>
        <AccordionTrigger>Где данные?</AccordionTrigger>
        <AccordionContent>В базе.</AccordionContent>
      </AccordionItem>
    </Accordion>
  );
}

// FAQ block (owner, 08.12): the API of shadcn's Accordion on native <details>,
// so answers stay in the HTML for search engines and need no JavaScript.
describe("Accordion", () => {
  it("one group of <details>: opening one closes the others", () => {
    const { container } = render(<Faq />);
    const items = container.querySelectorAll("details");
    expect(items).toHaveLength(2);
    for (const d of items) expect(d.getAttribute("name")).toBe("faq");
  });

  it("answers are in the markup while closed, questions are the summaries", () => {
    const { container } = render(<Faq />);
    expect(container.querySelector("details")?.open).toBe(false);
    expect(screen.getByText("Да.")).toBeInTheDocument();
    expect(screen.getByText("Это бесплатно?").closest("summary")).not.toBeNull();
  });

  it("an item opened by default", () => {
    const { container } = render(
      <Accordion name="x">
        <AccordionItem open>
          <AccordionTrigger>В</AccordionTrigger>
          <AccordionContent>О</AccordionContent>
        </AccordionItem>
      </Accordion>,
    );
    expect(container.querySelector("details")?.open).toBe(true);
  });

  it("gives the shared name only to items, not to other children", () => {
    const { container } = render(
      <Accordion name="faq">
        <p data-testid="note">Справка</p>
        <AccordionItem><AccordionTrigger>Вопрос</AccordionTrigger><AccordionContent>Ответ</AccordionContent></AccordionItem>
      </Accordion>,
    );
    expect(container.querySelector("[data-testid=note]")).not.toHaveAttribute("name");
    expect(container.querySelector("details")).toHaveAttribute("name", "faq");
  });
});
