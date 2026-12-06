// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { deferred, json, mockFetch, sentBody } from "@/test/fetch";
import { PartyForm } from "./PartyForm";

const saved = { party: { id: "p1", kind: "org", title: "ООО «Ромашка»", data: {}, createdAt: "", updatedAt: "" } };
const form = (props: Partial<Parameters<typeof PartyForm>[0]> = {}) => {
  const onSaved = vi.fn();
  render(<PartyForm onSaved={onSaved} onCancel={() => {}} {...props} />);
  return onSaved;
};

describe("PartyForm: kind", () => {
  it("switches the kind like a radio group and changes the fields", async () => {
    form();
    const [org, ip, person] = screen.getAllByRole("radio");
    expect(org).toHaveAttribute("aria-checked", "true");
    expect(screen.getByLabelText("КПП")).toBeInTheDocument();
    await userEvent.click(person);
    expect(person).toHaveAttribute("aria-checked", "true");
    expect(org).toHaveAttribute("aria-checked", "false");
    expect(screen.queryByLabelText("КПП")).not.toBeInTheDocument();
    expect(screen.getByLabelText("Паспорт РФ: серия и номер")).toHaveAccessibleDescription("Не передаётся ИИ");
    await userEvent.click(ip);
    expect(screen.getByLabelText("ОГРНИП")).toBeInTheDocument();
  });

  it("with one allowed kind shows no switch", () => {
    form({ allowedKinds: ["person"] });
    expect(screen.queryByRole("radiogroup")).not.toBeInTheDocument();
    expect(screen.getByLabelText("ФИО")).toBeInTheDocument();
  });
});

describe("PartyForm: digit fields", () => {
  // max-1, max, max+1 for each requisite; letters and spaces are dropped.
  it.each([
    ["ИНН", 12],
    ["ОГРН", 15],
    ["БИК", 9],
    ["Расчётный счёт", 20],
    ["Корр. счёт", 20],
  ])("%s keeps digits only, at most %i", async (label, max) => {
    form();
    const box = screen.getByLabelText(label);
    expect(box).toHaveAttribute("inputmode", "numeric");
    await userEvent.type(box, "1".repeat(max - 1));
    expect(box).toHaveValue("1".repeat(max - 1));
    await userEvent.type(box, "2");
    expect(box).toHaveValue("1".repeat(max - 1) + "2");
    await userEvent.type(box, "3");
    expect(box).toHaveValue("1".repeat(max - 1) + "2");
  });

  // Was a bug: the native maxLength cut the pasted text before the digit
  // filter, so «ИНН 7707083893» became 77070838.
  it.each([
    ["77-07 0838 93abc", "7707083893"],
    ["ИНН 7707083893", "7707083893"],
    ["ИНН/КПП 500100732259 / 0", "500100732259"],
  ])("paste %j → %s", async (pasted, want) => {
    form();
    const box = screen.getByLabelText("ИНН");
    await userEvent.click(box);
    await userEvent.paste(pasted);
    expect(box).toHaveValue(want);
  });
});

describe("PartyForm: text fields", () => {
  // The server refuses values over 500 characters: every text field stops there.
  it.each(["Полное наименование", "КПП", "Юридический адрес", "Телефон", "Почта"])("%s is limited to 500 characters", (label) => {
    form();
    expect(screen.getByLabelText(label)).toHaveAttribute("maxlength", "500");
  });

  it("keeps Unicode, emoji and HTML as plain text", async () => {
    const fetch = mockFetch(json(201, saved));
    form();
    fireEvent.change(screen.getByLabelText("Полное наименование"), { target: { value: "ООО «Ёлка 🎄» <b>x</b>" } });
    await userEvent.click(screen.getByRole("button", { name: "Создать карточку" }));
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(sentBody(fetch)).toMatchObject({ kind: "org", title: "", data: { name: "ООО «Ёлка 🎄» <b>x</b>" } });
    expect(document.querySelector("b")).toBeNull();
  });
});

describe("PartyForm: foreign document", () => {
  it("the checkbox swaps the RF passport field for a free-text document and sends the flag", async () => {
    const fetch = mockFetch(json(201, saved));
    form({ allowedKinds: ["person"] });
    const flag = screen.getByRole("checkbox", { name: "Иностранный документ" });
    expect(flag).not.toBeChecked();
    expect(screen.queryByLabelText("Документ, удостоверяющий личность")).not.toBeInTheDocument();
    await userEvent.type(screen.getByLabelText("ФИО"), "John Smith");
    await userEvent.type(screen.getByLabelText("Паспорт РФ: серия и номер"), "AB 1234567");
    await userEvent.click(flag);
    // Same value, new label: the text typed so far is kept.
    const doc = screen.getByLabelText("Документ, удостоверяющий личность");
    expect(doc).toHaveValue("AB 1234567");
    expect(doc).toHaveAccessibleDescription("Не передаётся ИИ");
    expect(doc).toHaveAttribute("maxLength", "500");
    await userEvent.click(screen.getByRole("button", { name: "Создать карточку" }));
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
    expect(sentBody(fetch)).toMatchObject({ kind: "person", data: { passport: "AB 1234567", passport_foreign: "true" } });
  });

  it("unchecking drops the flag from the request", async () => {
    const fetch = mockFetch(json(200, saved));
    const initial = { id: "p2", kind: "person" as const, title: "John", data: { name: "John", passport: "AB 1", passport_foreign: "true" }, createdAt: "", updatedAt: "" };
    form({ initial });
    const flag = screen.getByRole("checkbox", { name: "Иностранный документ" });
    expect(flag).toBeChecked();
    await userEvent.click(flag);
    expect(screen.getByLabelText("Паспорт РФ: серия и номер")).toHaveValue("AB 1");
    await userEvent.click(screen.getByRole("button", { name: "Сохранить" }));
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
    expect((sentBody(fetch) as { data: Record<string, string> }).data).not.toHaveProperty("passport_foreign");
  });

  it("organizations have no such checkbox", () => {
    form({ allowedKinds: ["org"] });
    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
  });
});

describe("PartyForm: submit", () => {
  it("server field errors land under their fields", async () => {
    mockFetch(json(422, { error: "validation", message: "Проверьте реквизиты", fields: { inn: "Неверная контрольная сумма ИНН", name: "Укажите наименование или ФИО" } }));
    form();
    await userEvent.type(screen.getByLabelText("ИНН"), "1234567890");
    await userEvent.click(screen.getByRole("button", { name: "Создать карточку" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Проверьте реквизиты");
    expect(screen.getByLabelText("ИНН")).toHaveAccessibleDescription("Неверная контрольная сумма ИНН");
    expect(screen.getByLabelText("ИНН")).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText("Полное наименование")).toHaveAccessibleDescription("Укажите наименование или ФИО");
  });

  it("network down: says so instead of staying silent", async () => {
    mockFetch(new TypeError("Failed to fetch"));
    form();
    await userEvent.click(screen.getByRole("button", { name: "Создать карточку" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Сеть недоступна");
  });

  it("double submit: one request, then onSaved", async () => {
    const reply = deferred<Response>();
    const fetch = mockFetch(reply.promise);
    const onSaved = form();
    const button = screen.getByRole("button", { name: "Создать карточку" });
    await userEvent.click(button);
    expect(button).toBeDisabled();
    await userEvent.click(button);
    expect(fetch).toHaveBeenCalledTimes(1);
    reply.resolve(json(201, saved));
    await waitFor(() => expect(onSaved).toHaveBeenCalledWith(saved.party));
  });

  it("editing uses PUT on the card's address", async () => {
    const fetch = mockFetch(json(200, saved));
    form({ initial: { ...saved.party, kind: "org", data: { name: "ООО «Ромашка»" } } });
    expect(screen.getByLabelText("Полное наименование")).toHaveValue("ООО «Ромашка»");
    await userEvent.click(screen.getByRole("button", { name: "Сохранить" }));
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(String(fetch.mock.calls[0][0])).toBe("/api/parties/p1");
    expect((fetch.mock.calls[0][1] as RequestInit).method).toBe("PUT");
  });
});
