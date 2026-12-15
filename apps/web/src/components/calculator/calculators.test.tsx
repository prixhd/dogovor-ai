// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import path from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DutyRates, RatesAnswer } from "@/lib/duty";
import { deferred, json, routeFetch } from "@/test/fetch";
import { Calculator } from "./Calculator";
import { CalculatorTabs } from "./CalculatorTabs";
import { DutyCalculator } from "./DutyCalculator";

const result = { interest: "123.45", debtEnd: "1000.00", days: 31, periods: [] };
const rates = { rates: [{ from: "2016-08-01", rate: "10.50" }], checked: "2026-12-01" };
// The duty rates the server seeds, so these tests count by the same numbers.
// jsdom gives import.meta.url an http scheme, so the path is from apps/web.
const dutyRates: RatesAnswer = {
  rates: JSON.parse(readFileSync(path.resolve("../api/internal/calc/rates_default.json"), "utf8")) as DutyRates,
  changed: false,
  checkedAt: null,
  courtCalcUrl: "https://msk.arbitr.ru/process/duty/calc",
};

/** Answers /calc/rates; /calc/395 with `calc` (or a ready result). */
function api(calc?: () => Response | Promise<Response>) {
  return routeFetch((url) => {
    if (url === "/api/calc/rates") return json(200, rates);
    if (url === "/api/calc/395") return calc ? calc() : json(200, result);
    return json(404, { error: "not_found", message: "Не найдено" });
  });
}
const calls395 = (fetch: ReturnType<typeof routeFetch>) => fetch.mock.calls.filter(([u]) => u === "/api/calc/395");
const amount = () => screen.getByLabelText("Сумма долга, ₽");
const from = () => screen.getByLabelText("Начало просрочки");
const to = () => screen.getByLabelText("Окончание");
const untilToday = () => screen.getByRole("checkbox", { name: "По сегодняшний день" });
const submit = () => screen.getByRole("button", { name: "Рассчитать" });

/** Fills a valid 2024 period with the given sum. */
async function fill(sum: string) {
  const u = userEvent.setup();
  if (sum) await u.type(amount(), sum);
  fireEvent.change(from(), { target: { value: "2024-01-10" } });
  await u.click(untilToday());
  fireEvent.change(to(), { target: { value: "2024-02-10" } });
  return u;
}

beforeEach(() => {
  window.history.replaceState(null, "", "/calculator");
});

describe("CalculatorTabs", () => {
  it("switches tabs: aria-selected, the visible panel and the address", async () => {
    api();
    render(<CalculatorTabs initial="interest" rates={dutyRates} />);
    const [interest, duty] = screen.getAllByRole("tab");
    expect(interest).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tabpanel", { name: /395/ })).toBeVisible();
    await userEvent.click(duty);
    expect(duty).toHaveAttribute("aria-selected", "true");
    expect(interest).toHaveAttribute("aria-selected", "false");
    expect(document.getElementById("calc-panel-interest")).not.toBeVisible();
    expect(screen.getByRole("tabpanel", { name: "Госпошлина" })).toBeVisible();
    expect(window.location.search).toBe("?tab=duty");
    await userEvent.click(interest);
    expect(window.location.search).toBe("");
  });

  it("keeps what was typed when switching away and back", async () => {
    api();
    render(<CalculatorTabs initial="interest" rates={dutyRates} />);
    await userEvent.type(amount(), "5000");
    await userEvent.click(screen.getByRole("tab", { name: "Госпошлина" }));
    await userEvent.click(screen.getByRole("tab", { name: /395/ }));
    expect(amount()).toHaveValue("5000");
  });
});

describe("Calculator (art. 395): the debt sum", () => {
  // The client accepts 0,01 … 10 000 000 000 ₽ with at most 2 decimals; the
  // server (parseRub) has the same rule.
  it.each([
    ["0", false],
    ["0,00", false],
    ["0,01", true],
    ["0,001", false],
    ["150 000,50", true],
    ["150\u00a0000", true],
    ["9999999999,99", true],
    ["10000000000", true],
    ["10 000 000 000,00", true],
    ["10000000000,01", false],
    ["99999999999999", false],
    ["-100", false],
    ["1e5", false],
    ["1\t000", false], // a tab is not a group separator (as on the server)
    ["abc", false],
    ["١٢٣", false], // Arabic-Indic digits
    ["<b>1</b>", false],
  ])("sum %j → accepted: %s", async (sum, ok) => {
    const fetch = api();
    render(<Calculator />);
    const u = await fill(sum);
    await u.click(submit());
    if (ok) {
      await waitFor(() => expect(calls395(fetch)).toHaveLength(1));
    } else {
      expect(await screen.findByRole("alert")).toHaveTextContent("Укажите сумму долга от 0,01 до 10 000 000 000");
      expect(calls395(fetch)).toHaveLength(0);
    }
  });

  it("empty sum: the same message, no request", async () => {
    const fetch = api();
    render(<Calculator />);
    const u = await fill("");
    await u.click(submit());
    expect(await screen.findByRole("alert")).toHaveTextContent("Укажите сумму долга");
    expect(calls395(fetch)).toHaveLength(0);
  });
});

describe("Calculator (art. 395): dates and toggles", () => {
  it("«По сегодняшний день» is on by default and locks the end date", async () => {
    api();
    render(<Calculator />);
    expect(untilToday()).toBeChecked();
    expect(to()).toBeDisabled();
    await userEvent.click(untilToday());
    expect(to()).toBeEnabled();
  });

  it("the start date before 01.08.2016 is refused; 01.08.2016 is accepted", async () => {
    const fetch = api();
    render(<Calculator />);
    const u = await fill("1000");
    fireEvent.change(from(), { target: { value: "2016-07-31" } });
    await u.click(submit());
    expect(await screen.findByRole("alert")).toHaveTextContent("с 01.08.2016");
    fireEvent.change(from(), { target: { value: "2016-08-01" } });
    await u.click(submit());
    await waitFor(() => expect(calls395(fetch)).toHaveLength(1));
  });

  it("start after end is refused; the same day is accepted", async () => {
    const fetch = api();
    render(<Calculator />);
    const u = await fill("1000");
    fireEvent.change(from(), { target: { value: "2024-02-11" } });
    await u.click(submit());
    expect(await screen.findByRole("alert")).toHaveTextContent("позже даты окончания");
    fireEvent.change(from(), { target: { value: "2024-02-10" } });
    await u.click(submit());
    await waitFor(() => expect(calls395(fetch)).toHaveLength(1));
  });

  it("the moratorium box goes into the request", async () => {
    const fetch = api();
    render(<Calculator />);
    const u = await fill("1000");
    await u.click(screen.getByRole("checkbox", { name: /мораторий/ }));
    await u.click(submit());
    await waitFor(() => expect(calls395(fetch)).toHaveLength(1));
    const body = JSON.parse(String((calls395(fetch)[0][1] as RequestInit).body));
    expect(body).toMatchObject({ amount: "1000", from: "2024-01-10", to: "2024-02-10", excludeMoratorium: true, payments: [], increases: [] });
  });
});

describe("Calculator (art. 395): payments list", () => {
  it("adds and removes rows; an empty row is ignored, a half-filled one is refused", async () => {
    const fetch = api();
    render(<Calculator />);
    const u = await fill("1000");
    const pays = screen.getByRole("group", { name: "Частичные оплаты" });
    await u.click(within(pays).getByRole("button", { name: "Добавить" }));
    await u.click(within(pays).getByRole("button", { name: "Добавить" }));
    expect(within(pays).getAllByPlaceholderText("Сумма, ₽")).toHaveLength(2);
    // Two empty rows: left out of the request.
    await u.click(submit());
    await waitFor(() => expect(calls395(fetch)).toHaveLength(1));
    // A sum without a date: refused before the request.
    await u.type(within(pays).getByLabelText("Частичные оплаты: сумма 1"), "100");
    await u.click(submit());
    expect(await screen.findByRole("alert")).toHaveTextContent("Проверьте даты и суммы оплат");
    expect(calls395(fetch)).toHaveLength(1);
    await u.click(within(pays).getByRole("button", { name: "Удалить: частичные оплаты 1" }));
    expect(within(pays).getAllByPlaceholderText("Сумма, ₽")).toHaveLength(1);
  });

  it("stops offering «Добавить» at 100 rows (the server's limit)", async () => {
    api();
    render(<Calculator />);
    const pays = screen.getByRole("group", { name: "Частичные оплаты" });
    // getByRole rebuilds the accessibility tree on every call: 99 of them
    // over a growing list took 9 s on CI. The text query is cheap.
    const add = () => within(pays).getByText("Добавить", { selector: "button" });
    for (let i = 0; i < 99; i++) fireEvent.click(add());
    expect(within(pays).getAllByPlaceholderText("Сумма, ₽")).toHaveLength(99);
    fireEvent.click(within(pays).getByRole("button", { name: "Добавить" }));
    expect(within(pays).getAllByPlaceholderText("Сумма, ₽")).toHaveLength(100);
    expect(within(pays).queryByRole("button", { name: "Добавить" })).not.toBeInTheDocument();
  });
});

describe("Calculator (art. 395): submit", () => {
  it("double submit sends one request; the result appears", async () => {
    const reply = deferred<Response>();
    const fetch = api(() => reply.promise);
    render(<Calculator />);
    const u = await fill("1000");
    await u.click(submit());
    expect(submit()).toBeDisabled();
    await u.click(submit());
    expect(calls395(fetch)).toHaveLength(1);
    reply.resolve(json(200, result));
    expect(await screen.findByTestId("calc-total")).toHaveTextContent("123,45");
  });

  it("a server refusal shows its message and clears the old result", async () => {
    let n = 0;
    api(() => (n++ === 0 ? json(200, result) : json(400, { error: "bad_range", message: "Слишком длинный период" })));
    render(<Calculator />);
    const u = await fill("1000");
    await u.click(submit());
    expect(await screen.findByTestId("calc-total")).toBeInTheDocument();
    await u.click(submit());
    expect(await screen.findByRole("alert")).toHaveTextContent("Слишком длинный период");
    expect(screen.queryByTestId("calc-total")).not.toBeInTheDocument();
  });
});

describe("DutyCalculator", () => {
  afterEach(() => { vi.unstubAllGlobals(); });
  const court = () => screen.getByRole("group", { name: "Суд" });
  const sum = () => screen.getByRole("textbox");
  const resultBox = () => screen.getByTestId("duty-result");

  it.each([
    ["ok", ""],
    ["check_failed", "не удалось сверить"],
    ["mismatch", "отличаются"],
    ["stale", "Свежей сверки нет"],
  ])("keeps the arbitration amount and reports %s", async (verification, text) => {
    render(<DutyCalculator rates={{ ...dutyRates, verification }} />);
    await userEvent.click(within(court()).getByRole("button", { name: "Арбитражный суд" }));
    await userEvent.clear(sum());
    await userEvent.type(sum(), "500000");
    expect(resultBox()).toHaveTextContent("30 000 ₽");
    if (text) expect(within(resultBox()).getByRole("status")).toHaveTextContent(text);
    else expect(within(resultBox()).queryByRole("status")).toBeNull();
  });

  it("prints both warnings alongside the same duty", async () => {
    vi.stubGlobal("fetch", async () => json(200, {
      available: true, verification: "check_failed", site: "msk.arbitr.ru", requisites: { purpose: "Тест" },
    }));
    render(<DutyCalculator rates={{ ...dutyRates, verification: "stale" }} />);
    await userEvent.click(within(court()).getByRole("button", { name: "Арбитражный суд" }));
    await userEvent.click(screen.getByRole("radio", { name: "Арбитражный суд г. Москвы" }));
    await userEvent.click(screen.getByRole("button", { name: "Квитанция для оплаты" }));
    const paper = await screen.findByTestId("duty-slip-print");
    expect(paper).toHaveTextContent("Свежей сверки нет");
    expect(paper).toHaveTextContent("Реквизиты не удалось сверить");
    expect(paper).toHaveTextContent("17 500");
  });

  it("starts with 250 000 ₽ in a general court", () => {
    render(<DutyCalculator rates={dutyRates} />);
    expect(within(court()).getByRole("button", { name: "Суд общей юрисдикции" })).toHaveAttribute("aria-pressed", "true");
    expect(sum()).toHaveValue("250 000");
    expect(resultBox()).toHaveTextContent("8 500 ₽");
  });

  // Band edges of art. 333.19: 100 000 → 4 000; just above adds 3 %.
  it.each([
    ["99999", "4 000 ₽"],
    ["100000", "4 000 ₽"],
    ["100001", "4 000 ₽"],
    ["300000", "10 000 ₽"],
    ["300 000,00", "10 000 ₽"],
    ["1000000000", "900 000 ₽"], // the cap
  ])("general court, claim %j → %s", async (value, want) => {
    render(<DutyCalculator rates={dutyRates} />);
    await userEvent.clear(sum());
    await userEvent.type(sum(), value);
    expect(resultBox()).toHaveTextContent(want);
  });

  it.each(["", "0", "-1", "abc"])("sum %j → asks for the claim price", async (value) => {
    render(<DutyCalculator rates={dutyRates} />);
    await userEvent.clear(sum());
    if (value) await userEvent.type(sum(), value);
    expect(resultBox()).toHaveTextContent("Введите цену иска");
  });

  // Was a finding: Number() took «1e6» and «0x10» as 1 000 000 and 16. Now
  // the field reads sums like the 395 calculator and the server.
  it.each(["1e6", "0x10", "1\t000", "Infinity", "+5"])("sum %j → asks for the claim price", async (value) => {
    render(<DutyCalculator rates={dutyRates} />);
    await userEvent.clear(sum());
    await userEvent.type(sum(), value);
    expect(resultBox()).toHaveTextContent("Введите цену иска");
  });

  it.each([
    ["250\u00a0000", "8 500 ₽"],
    ["250\u202f000", "8 500 ₽"],
    ["100 000,50", "4 000 ₽"],
  ])("sum %j with group separators → %s", (value, want) => {
    render(<DutyCalculator rates={dutyRates} />);
    fireEvent.change(sum(), { target: { value } });
    expect(resultBox()).toHaveTextContent(want);
  });

  it("cuts the sum at 20 characters", async () => {
    render(<DutyCalculator rates={dutyRates} />);
    await userEvent.clear(sum());
    await userEvent.type(sum(), "1".repeat(25));
    expect(sum()).toHaveValue("1".repeat(20));
  });

  it("court toggle: arbitration shows the kind list and the plaintiff; back resets the kind", async () => {
    render(<DutyCalculator rates={dutyRates} />);
    await userEvent.click(within(court()).getByRole("button", { name: "Арбитражный суд" }));
    expect(within(court()).getByRole("button", { name: "Арбитражный суд" })).toHaveAttribute("aria-pressed", "true");
    const kind = screen.getByRole("combobox", { name: "Вид заявления" });
    expect(screen.getByRole("group", { name: "Истец" })).toBeInTheDocument();
    await userEvent.selectOptions(kind, "appeal");
    // A fixed-rate kind needs no sum.
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
    expect(resultBox()).toHaveTextContent("10 000 ₽");
    await userEvent.click(within(screen.getByRole("group", { name: "Истец" })).getByRole("button", { name: "Юридическое лицо" }));
    expect(resultBox()).toHaveTextContent("30 000 ₽");
    await userEvent.click(within(court()).getByRole("button", { name: "Суд общей юрисдикции" }));
    expect(within(screen.getByRole("group", { name: "Документ" })).getByRole("button", { name: "Исковое заявление" })).toHaveAttribute("aria-pressed", "true");
  });

  it("payment slip: shown for Moscow courts, closed again when the sum changes", async () => {
    render(<DutyCalculator rates={dutyRates} />);
    await userEvent.click(within(court()).getByRole("button", { name: "Арбитражный суд" }));
    expect(screen.queryByRole("button", { name: "Квитанция для оплаты" })).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("radio", { name: "Другой суд" }));
    expect(screen.getByText(/Реквизиты возьмите на сайте своего суда/)).toBeInTheDocument();
    await userEvent.click(screen.getByRole("radio", { name: "Арбитражный суд г. Москвы" }));
    await userEvent.click(screen.getByRole("button", { name: "Квитанция для оплаты" }));
    expect(screen.queryByRole("button", { name: "Квитанция для оплаты" })).not.toBeInTheDocument();
    await userEvent.type(sum(), "1");
    expect(screen.getByRole("button", { name: "Квитанция для оплаты" })).toBeInTheDocument();
  });
});

vi.mock("@/components/ui/Toast", () => ({ useToast: () => () => {} }));
