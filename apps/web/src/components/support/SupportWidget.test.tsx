// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { deferred, json, mockFetch, sentBody } from "@/test/fetch";
import { LinkMock, nav, navigationMock } from "@/test/next";
import { SupportWidget } from "./SupportWidget";

vi.mock("next/navigation", () => navigationMock);
vi.mock("next/link", () => ({ default: LinkMock }));
vi.mock("@/components/lawyer/LawyerThread", () => ({ LawyerThread: ({ requestId }: { requestId: string }) => <p>Переписка {requestId}</p> }));
const auth = { user: null as null | { email: string }, loading: false };
vi.mock("@/lib/auth", () => ({ useAuth: () => auth }));
// The captcha is off here (no keys): these tests count the widget's own requests.
vi.mock("@/components/ui/Captcha", () => ({ useCaptcha: () => ({ widget: null, token: "", reset: () => {} }) }));

const created = { request: { id: "req-1" } };
const box = () => screen.getByLabelText("Опишите вопрос");
const mail = () => screen.getByLabelText(/^Почта для ответа/);
const send = () => screen.getByRole("button", { name: "Отправить" });

/** Opens the compose step for a guest writing to support. */
function compose(onClose = vi.fn()) {
  render(<SupportWidget start={{ topic: "support", category: "other" }} contacts={[]} onClose={onClose} />);
  return onClose;
}

beforeEach(() => {
  nav.reset("", "/c/nda");
  auth.user = null;
  auth.loading = false;
});

describe("SupportWidget: steps", () => {
  it("topic → category → compose, and back", async () => {
    render(<SupportWidget start={{}} contacts={[]} onClose={() => {}} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Проблема с сайтом" }));
    expect(screen.getByText("Что случилось?")).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Не могу войти" }));
    expect(box()).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Назад" }));
    expect(screen.getByText("Что случилось?")).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Назад" }));
    expect(screen.getByText("С чем помочь?")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Назад" })).not.toBeInTheDocument();
  });

  it("a guest asking the lawyer is sent to log in, back to this page", async () => {
    render(<SupportWidget start={{ topic: "lawyer", category: "review" }} contacts={[]} onClose={() => {}} />);
    expect(screen.getByRole("link", { name: "Войти" })).toHaveAttribute("href", "/login?next=%2Fc%2Fnda");
    expect(screen.queryByLabelText("Опишите вопрос")).not.toBeInTheDocument();
  });

  it("while the session loads, shows a status instead of the guest form", () => {
    auth.loading = true;
    render(<SupportWidget start={{ topic: "lawyer", category: "review" }} contacts={[]} onClose={() => {}} />);
    expect(screen.getByRole("status")).toHaveTextContent("Загрузка");
  });

  it("closes with Escape and with the close button", async () => {
    const onClose = compose();
    await userEvent.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
    await userEvent.click(screen.getByRole("button", { name: "Закрыть помощь" }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });

  it("contacts: says they are coming when there are none", async () => {
    render(<SupportWidget start={{ topic: "contacts" }} contacts={[]} onClose={() => {}} />);
    expect(screen.getByText(/контакты скоро появятся/)).toBeInTheDocument();
  });
});

describe("SupportWidget: the message", () => {
  // Boundaries: 10..2000 characters after trimming (server: the same, in runes).
  it.each([
    ["", false],
    ["          ", false],
    ["123456789", false],
    ["   123456789   ", false],
    ["1234567890", true],
    ["😀😀😀😀😀😀😀😀😀😀", true], // 10 code points, 20 UTF-16 units
  ])("message %j → sent: %s", async (text, ok) => {
    const fetch = mockFetch(json(201, created));
    compose();
    const u = userEvent.setup();
    if (text) fireEvent.change(box(), { target: { value: text } });
    await u.type(mail(), "a@b.ru");
    await u.click(send());
    if (ok) await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
    else {
      expect(await screen.findByRole("alert")).toHaveTextContent("Напишите хотя бы 10 символов");
      expect(fetch).not.toHaveBeenCalled();
    }
  });

  it.each([
    [1999, 1999],
    [2000, 2000],
    [2001, 2000],
    [5000, 2000],
  ])("typing %i characters keeps %i", (typed, kept) => {
    compose();
    fireEvent.change(box(), { target: { value: "я".repeat(typed) } });
    expect((box() as HTMLTextAreaElement).value).toHaveLength(kept);
  });

  // Was a finding: the cut counted UTF-16 units, split an emoji at the edge
  // and kept 1000 of 2000 emoji. Now it counts characters, as the server.
  it("the 2000 cut keeps whole emoji", () => {
    compose();
    fireEvent.change(box(), { target: { value: "a".repeat(1999) + "😀😀" } });
    expect([...(box() as HTMLTextAreaElement).value]).toHaveLength(2000);
    expect((box() as HTMLTextAreaElement).value.endsWith("a😀")).toBe(true);
  });

  it("2000 emoji are kept in full, the 2001st is cut", () => {
    compose();
    fireEvent.change(box(), { target: { value: "😀".repeat(2001) } });
    expect((box() as HTMLTextAreaElement).value).toBe("😀".repeat(2000));
  });

  it("trims the message, keeps HTML as plain text, type=email drops the spaces", async () => {
    const fetch = mockFetch(json(201, created));
    compose();
    const u = userEvent.setup();
    fireEvent.change(box(), { target: { value: "  <img src=x onerror=alert(1)> не работает  " } });
    await u.type(mail(), " A@B.ru ");
    await u.click(send());
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(sentBody(fetch)).toMatchObject({ topic: "support", category: "other", message: "<img src=x onerror=alert(1)> не работает", email: "A@B.ru", website: "" });
    expect(document.querySelector("img")).toBeNull();
  });

  it.each(["", "a@b", "a b@c.ru", "@b.ru", "почта"])("guest email %j is refused before the request", async (email) => {
    const fetch = mockFetch(json(201, created));
    compose();
    const u = userEvent.setup();
    fireEvent.change(box(), { target: { value: "Не открывается документ" } });
    if (email) await u.type(mail(), email);
    await u.click(send());
    expect(await screen.findByRole("alert")).toHaveTextContent("Укажите почту для ответа");
    expect(fetch).not.toHaveBeenCalled();
  });

  it("a signed-in user is not asked for an email", async () => {
    auth.user = { email: "u@b.ru" };
    const fetch = mockFetch(json(201, created));
    compose();
    expect(screen.queryByLabelText(/^Почта для ответа/)).not.toBeInTheDocument();
    fireEvent.change(box(), { target: { value: "Не открывается документ" } });
    await userEvent.click(send());
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(sentBody(fetch).email).toBeUndefined();
    expect(await screen.findByText("Переписка req-1")).toBeInTheDocument();
  });

  it("double send: busy button, one request", async () => {
    const reply = deferred<Response>();
    const fetch = mockFetch(reply.promise);
    compose();
    const u = userEvent.setup();
    fireEvent.change(box(), { target: { value: "Не открывается документ" } });
    await u.type(mail(), "a@b.ru");
    await u.click(send());
    expect(send()).toBeDisabled();
    await u.click(send());
    expect(fetch).toHaveBeenCalledTimes(1);
    reply.resolve(json(201, created));
    expect(await screen.findByText("Переписка req-1")).toBeInTheDocument();
  });

  it("a rate limit shows the server's message and keeps the text", async () => {
    mockFetch(json(429, { error: "rate_limited", message: "Слишком много обращений. Попробуйте завтра" }));
    compose();
    const u = userEvent.setup();
    fireEvent.change(box(), { target: { value: "Не открывается документ" } });
    await u.type(mail(), "a@b.ru");
    await u.click(send());
    expect(await screen.findByRole("alert")).toHaveTextContent("Слишком много обращений");
    expect(box()).toHaveValue("Не открывается документ");
  });
});
