import { afterEach, describe, expect, it, vi } from "vitest";
import { categories, createSupportRequest, guestEmailOk, messageError, sentAddress, widgetStep } from "./support";

describe("widgetStep", () => {
  const base = { topic: null, category: null, signedIn: false, requestId: null, sentTo: null } as Parameters<typeof widgetStep>[0];
  it("starts with the topic", () => expect(widgetStep(base)).toBe("topic"));
  it("shows the contacts", () => expect(widgetStep({ ...base, topic: "contacts" })).toBe("contacts"));
  it("asks the category next", () => expect(widgetStep({ ...base, topic: "lawyer" })).toBe("category"));
  it("asks a guest to sign in for the lawyer", () => expect(widgetStep({ ...base, topic: "lawyer", category: "draft" })).toBe("login"));
  it("lets a guest write to support", () => expect(widgetStep({ ...base, topic: "support", category: "login" })).toBe("compose"));
  it("lets a user write to the lawyer", () => expect(widgetStep({ ...base, topic: "lawyer", category: "court", signedIn: true })).toBe("compose"));
  it("confirms a guest's request", () => expect(widgetStep({ ...base, topic: "support", category: "login", sentTo: "a@b.ru" })).toBe("sent"));
  it("opens a user's thread", () => expect(widgetStep({ ...base, topic: "lawyer", category: "court", signedIn: true, requestId: "r1" })).toBe("thread"));
  // Until the session is known a signed-in user must not see the guest step.
  it("waits for the session before sign-in or the question", () => {
    expect(widgetStep({ ...base, topic: "lawyer", category: "draft", authLoading: true })).toBe("wait");
    expect(widgetStep({ ...base, topic: "support", category: "login", authLoading: true })).toBe("wait");
    expect(widgetStep({ ...base, topic: "support", authLoading: true })).toBe("category");
  });
});

// "Ответ придёт на …" always names an address, also for a signed-in user.
describe("sentAddress", () => {
  it("uses the account's email for a user", () => expect(sentAddress("User@Example.test", "")).toBe("user@example.test"));
  it("uses the typed email for a guest", () => expect(sentAddress(null, " Guest@Example.test ")).toBe("guest@example.test"));
});

describe("messageError", () => {
  it("does not count control characters (the server drops them)", () => expect(messageError("абвгдежзи\u0007")).toBe("Напишите хотя бы 10 символов"));
  it("treats invisible characters as nothing", () => expect(messageError("\u200b".repeat(12) + " \u2060\ufeff")).toBe("Напишите хотя бы 10 символов"));
  it("keeps emoji joined by ZWJ", () => expect(messageError("вопрос 👨\u200d👩 тут")).toBeNull());
  it("wants at least 10 characters", () => expect(messageError("коротко")).toBe("Напишите хотя бы 10 символов"));
  it("allows 2000 at most", () => expect(messageError("я".repeat(2001))).toBe("Не длиннее 2000 символов"));
  it("accepts 10", () => expect(messageError("я".repeat(10))).toBeNull());
  it("ignores surrounding spaces", () => expect(messageError("   коротко   ")).toBe("Напишите хотя бы 10 символов"));
});

describe("categories", () => {
  it("match the server's lists", () => {
    expect(categories.lawyer.map((c) => c.label)).toEqual(["Составить документ", "Проверить документ", "Судебные документы", "Другое"]);
    expect(categories.support.map((c) => c.id)).toEqual(["login", "document", "billing", "other"]);
  });
});

describe("createSupportRequest", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("posts the widget request", async () => {
    const f = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>(async () => new Response(JSON.stringify({ sent: true }), { status: 201, headers: { "content-type": "application/json" } }));
    vi.stubGlobal("fetch", f);
    const r = await createSupportRequest({ topic: "support", category: "login", message: "не могу войти", email: "a@b.ru", website: "" });
    expect(r.sent).toBe(true);
    expect(String(f.mock.calls[0][0])).toMatch(/\/support\/requests$/);
    expect(JSON.parse(String(f.mock.calls[0][1]?.body))).toEqual({ topic: "support", category: "login", message: "не могу войти", email: "a@b.ru", website: "" });
  });
});

// The same rule as the server (net/mail, Latin only, as at sign-up).
describe("guestEmailOk", () => {
  it.each(["a@b.ru", "ivan.petrov+x@mail.example.com", " a@b.ru "])("accepts %s", (e) => expect(guestEmailOk(e)).toBe(true));
  it.each(["", "нет", "a@b", "a,b@c.d", "a b@c.d", "Имя <a@b.c>", "ivan@почта.рф", ".a@b.ru", "a..b@c.ru", "a.@b.ru", "a@b..ru", "a@b.ru.", "x".repeat(250) + "@b.ru"])("refuses %s", (e) =>
    expect(guestEmailOk(e)).toBe(false),
  );
});
