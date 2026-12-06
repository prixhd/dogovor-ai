// @vitest-environment jsdom
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { deferred, json, mockFetch, sentBody } from "@/test/fetch";
import { LinkMock, nav, navigationMock } from "@/test/next";
import { AuthForm } from "./AuthForm";

vi.mock("next/navigation", () => navigationMock);
vi.mock("next/link", () => ({ default: LinkMock }));
const refresh = vi.fn(async () => {});
vi.mock("@/lib/auth", () => ({ useAuth: () => ({ refresh }) }));

const user = () => userEvent.setup();
const email = () => screen.getByLabelText(/Почта/);
const password = () => screen.getByLabelText(/Пароль/);

beforeEach(() => {
  nav.reset();
  refresh.mockClear();
});

describe("AuthForm: login", () => {
  it("hides the password and gives the right autocomplete", () => {
    render(<AuthForm mode="login" />);
    expect(password()).toHaveAttribute("type", "password");
    expect(password()).toHaveAttribute("autocomplete", "current-password");
    expect(screen.queryByLabelText("Имя")).not.toBeInTheDocument();
    expect(screen.queryByRole("checkbox")).not.toBeInTheDocument();
  });

  it("wrong password: shows the server message, stays on the page, keeps the email", async () => {
    mockFetch(json(401, { error: "invalid_credentials", message: "Неверная почта или пароль" }));
    render(<AuthForm mode="login" />);
    const u = user();
    await u.type(email(), "a@b.ru");
    await u.type(password(), "wrong-password");
    await u.click(screen.getByRole("button", { name: "Войти" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Неверная почта или пароль");
    expect(nav.push).not.toHaveBeenCalled();
    expect(email()).toHaveValue("a@b.ru");
  });

  it("network down: says so in Russian", async () => {
    mockFetch(new TypeError("Failed to fetch"));
    render(<AuthForm mode="login" />);
    await user().click(screen.getByRole("button", { name: "Войти" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Сеть недоступна");
  });

  it("double submit: the button is busy while the request is in flight, one request goes", async () => {
    const reply = deferred<Response>();
    const fetch = mockFetch(reply.promise);
    render(<AuthForm mode="login" />);
    const u = user();
    await u.type(email(), "a@b.ru");
    await u.type(password(), "долгий-пароль");
    const button = screen.getByRole("button", { name: "Войти" });
    await u.click(button);
    expect(button).toBeDisabled();
    await u.click(button);
    await u.keyboard("{Enter}");
    expect(fetch).toHaveBeenCalledTimes(1);
    reply.resolve(json(200, { user: {} }));
    await waitFor(() => expect(nav.push).toHaveBeenCalledWith("/account"));
    expect(refresh).toHaveBeenCalled();
  });

  it("sends only email and password; type=email drops spaces, the password keeps them", async () => {
    const fetch = mockFetch(json(200, {}));
    render(<AuthForm mode="login" />);
    const u = user();
    await u.type(email(), " a@b.ru ");
    await u.type(password(), " пароль с пробелами ");
    await u.click(screen.getByRole("button", { name: "Войти" }));
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(sentBody(fetch)).toEqual({ email: "a@b.ru", password: " пароль с пробелами " });
  });

  it.each([
    ["/documents/1", "/documents/1"],
    ["//evil.example", "/account"],
    ["https://evil.example", "/account"],
  ])("after login goes to next=%s → %s (no open redirect)", async (next, want) => {
    nav.reset(`next=${encodeURIComponent(next)}`);
    mockFetch(json(200, {}));
    render(<AuthForm mode="login" />);
    await user().click(screen.getByRole("button", { name: "Войти" }));
    await waitFor(() => expect(nav.push).toHaveBeenCalledWith(want));
  });

  it("shows the Yandex error from the query", () => {
    nav.reset("error=yandex_failed");
    render(<AuthForm mode="login" />);
    expect(screen.getByRole("alert")).toHaveTextContent("Не удалось войти через Яндекс");
  });

  it("an unknown error code in the query shows nothing (no reflected text)", () => {
    nav.reset("error=%3Cscript%3Ealert(1)%3C%2Fscript%3E");
    render(<AuthForm mode="login" />);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});

describe("AuthForm: register", () => {
  it("has name, the password hint and the consent box", () => {
    render(<AuthForm mode="register" />);
    expect(screen.getByLabelText("Имя")).toBeInTheDocument();
    expect(password()).toHaveAttribute("autocomplete", "new-password");
    expect(password()).toHaveAccessibleDescription("Не короче 8 символов");
    expect(screen.getByRole("checkbox")).not.toBeChecked();
  });

  it("server field errors land under their fields and mark them invalid", async () => {
    mockFetch(
      json(422, {
        error: "validation",
        message: "Проверьте поля формы",
        fields: { email: "Введите корректный адрес почты латиницей", password: "Пароль должен быть не короче 8 символов", consent: "Нужно согласие" },
      }),
    );
    render(<AuthForm mode="register" />);
    const u = user();
    await u.type(email(), "почта@пример.рф");
    await u.type(password(), "1234567");
    await u.click(screen.getByRole("button", { name: "Зарегистрироваться" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Проверьте поля формы");
    expect(email()).toHaveAttribute("aria-invalid", "true");
    expect(email()).toHaveAccessibleDescription("Введите корректный адрес почты латиницей");
    expect(password()).toHaveAccessibleDescription("Пароль должен быть не короче 8 символов");
    expect(screen.getByRole("checkbox")).toHaveAttribute("aria-invalid", "true");
    expect(screen.getByText("Нужно согласие")).toBeInTheDocument();
  });

  it("errors clear on the next submit", async () => {
    mockFetch(json(422, { error: "validation", message: "Проверьте поля формы", fields: { password: "Слишком короткий" } }), json(200, {}));
    render(<AuthForm mode="register" />);
    const u = user();
    await u.click(screen.getByRole("button", { name: "Зарегистрироваться" }));
    expect(await screen.findByText("Слишком короткий")).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Зарегистрироваться" }));
    await waitFor(() => expect(screen.queryByText("Слишком короткий")).not.toBeInTheDocument());
  });

  it("sends name, consent and the password as is", async () => {
    const fetch = mockFetch(json(200, {}));
    render(<AuthForm mode="register" />);
    const u = user();
    await u.type(screen.getByLabelText("Имя"), "Анна 👩‍⚖️");
    await u.type(email(), "a@b.ru");
    await u.type(password(), "пароль🔐-8");
    await u.click(screen.getByRole("checkbox"));
    await u.click(screen.getByRole("button", { name: "Зарегистрироваться" }));
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(String(fetch.mock.calls[0][0])).toBe("/api/auth/register");
    expect(sentBody(fetch)).toEqual({ email: "a@b.ru", password: "пароль🔐-8", name: "Анна 👩‍⚖️", consent: true });
  });

  // Finding (docs/qa-test-matrix.md): the client sets no length limits; the
  // server checks the password (8..128 runes) and the name (≤100). The form
  // lets any length through and shows the server's answer.
  it("sets no client-side length limits on name and password", () => {
    render(<AuthForm mode="register" />);
    expect(password()).not.toHaveAttribute("maxlength");
    expect(password()).not.toHaveAttribute("minlength");
    expect(screen.getByLabelText("Имя")).not.toHaveAttribute("maxlength");
  });
});
