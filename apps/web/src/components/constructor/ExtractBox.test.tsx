// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { json, mockFetch, sentBody } from "@/test/fetch";
import type { Template } from "@/lib/template";
import { subscribePrivacyReview } from "@/lib/privacyReview";
import { ExtractBox } from "./ExtractBox";

const toast = vi.fn();
vi.mock("@/components/ui/Toast", () => ({ useToast: () => toast }));

const template = {
  slug: "supply",
  roles: [
    { id: "buyer", label: "Покупатель" },
    { id: "seller", label: "Поставщик" },
  ],
  steps: [{ fields: [{ id: "buyer_inn", label: "ИНН покупателя" }, { id: "buyer_name", label: "Наименование" }] }],
} as unknown as Template;

const toggle = () => screen.getByRole("button", { name: /Вставить реквизиты текстом/ });
const text = () => screen.getByLabelText("Текст с реквизитами");
const parse = () => screen.getByRole("button", { name: "Разобрать" });

describe("ExtractBox (collapsible)", () => {
  let unsubscribe: () => void;
  beforeEach(() => { unsubscribe = subscribePrivacyReview((review) => review?.finish(review.preview.parts)); });
  afterEach(() => unsubscribe());
  const localPreview = () => json(200, { privacyPreview: true, parts: [], localOnly: true });
  it("is collapsed at first, opens and closes with aria-expanded", async () => {
    render(<ExtractBox template={template} setData={() => {}} />);
    expect(toggle()).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByLabelText("Текст с реквизитами")).not.toBeInTheDocument();
    await userEvent.click(toggle());
    expect(toggle()).toHaveAttribute("aria-expanded", "true");
    expect(text()).toBeInTheDocument();
    await userEvent.click(toggle());
    expect(toggle()).toHaveAttribute("aria-expanded", "false");
  });

  it("opens with the keyboard", async () => {
    render(<ExtractBox template={template} setData={() => {}} />);
    toggle().focus();
    await userEvent.keyboard("{Enter}");
    expect(toggle()).toHaveAttribute("aria-expanded", "true");
  });

  // «Разобрать» needs at least 10 characters after trimming (the server too).
  it.each([
    ["", true],
    ["          ", true],
    ["123456789", true],
    [" 123456789 ", true],
    ["1234567890", false],
  ])("text %j → button disabled: %s", async (value, disabled) => {
    render(<ExtractBox template={template} setData={() => {}} />);
    await userEvent.click(toggle());
    fireEvent.change(text(), { target: { value } });
    if (disabled) expect(parse()).toBeDisabled();
    else expect(parse()).toBeEnabled();
  });

  it("the text is limited to 4000 characters", async () => {
    render(<ExtractBox template={template} setData={() => {}} />);
    await userEvent.click(toggle());
    expect(text()).toHaveAttribute("maxlength", "4000");
  });

  it("role switch, request, picking fields, apply closes the block", async () => {
    const fetch = mockFetch(localPreview(), json(200, { fields: { buyer_inn: "7707083893", buyer_name: "ООО «Ромашка»" }, warnings: { buyer_name: "Проверьте форму" } }));
    const setData = vi.fn();
    render(<ExtractBox template={template} setData={setData} />);
    const u = userEvent.setup();
    await u.click(toggle());
    await u.click(screen.getByRole("radio", { name: "Поставщик" }));
    expect(screen.getByRole("radio", { name: "Поставщик" })).toHaveAttribute("aria-checked", "true");
    fireEvent.change(text(), { target: { value: "ООО «Ромашка», ИНН 7707083893" } });
    await u.click(parse());
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
    expect(sentBody(fetch, 1)).toMatchObject({ templateSlug: "supply", role: "seller", text: "ООО «Ромашка», ИНН 7707083893", privacyReview: { confirmed: true, parts: [] } });
    const boxes = await screen.findAllByRole("checkbox");
    // A field with a warning starts unticked.
    expect(boxes[0]).toBeChecked();
    expect(boxes[1]).not.toBeChecked();
    await u.click(screen.getByRole("button", { name: "Подставить выбранное" }));
    const update = setData.mock.calls[0][0] as (d: object) => object;
    expect(update({ other: 1 })).toEqual({ other: 1, buyer_inn: "7707083893" });
    expect(toast).toHaveBeenCalledWith("Подставлено полей: 1", "success");
    expect(toggle()).toHaveAttribute("aria-expanded", "false");
  });

  it("nothing found: says so", async () => {
    mockFetch(localPreview(), json(200, { fields: {}, warnings: {} }));
    render(<ExtractBox template={template} setData={() => {}} />);
    await userEvent.click(toggle());
    fireEvent.change(text(), { target: { value: "просто какой-то текст" } });
    await userEvent.click(parse());
    expect(await screen.findByRole("alert")).toHaveTextContent("Не нашли реквизитов");
  });
});
