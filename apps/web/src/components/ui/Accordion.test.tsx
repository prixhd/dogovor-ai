// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "./Accordion";

function Faq() {
  return (
    <Accordion>
      <AccordionItem name="faq">
        <AccordionTrigger>Это бесплатно?</AccordionTrigger>
        <AccordionContent>Да.</AccordionContent>
      </AccordionItem>
      <AccordionItem name="faq">
        <AccordionTrigger>Где данные?</AccordionTrigger>
        <AccordionContent>В базе.</AccordionContent>
      </AccordionItem>
    </Accordion>
  );
}

// Items of one group share a `name` (passed to each item, /simplify 08.12).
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
      <Accordion>
        <AccordionItem name="x" open>
          <AccordionTrigger>В</AccordionTrigger>
          <AccordionContent>О</AccordionContent>
        </AccordionItem>
      </Accordion>,
    );
    expect(container.querySelector("details")?.open).toBe(true);
  });

});
