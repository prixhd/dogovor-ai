import { describe, expect, it } from "vitest";
import { articlesEnabled, contactsFrom, legalRows, telegramName } from "./siteInfo";

describe("site info from the environment", () => {
  it("shows no contacts until at least one is set", () => {
    expect(contactsFrom({})).toEqual([]);
    expect(contactsFrom({ CONTACT_EMAIL: "  " })).toEqual([]);
  });

  it("lists the contacts that are set as text to copy, never as links (owner, 05.12)", () => {
    const c = contactsFrom({ CONTACT_EMAIL: "help@example.ru", CONTACT_PHONE: "+7 900 000-00-00", CONTACT_TELEGRAM: "@dogovor_ai" });
    expect(c).toEqual([
      { kind: "email", label: "Почта", value: "help@example.ru" },
      { kind: "phone", label: "Телефон", value: "+7 900 000-00-00" },
      { kind: "telegram", label: "Telegram", value: "@dogovor_ai" },
    ]);
    for (const x of c) expect(x).not.toHaveProperty("href");
  });

  it("normalises a Telegram link to @name and skips values that cannot be contacts", () => {
    expect(contactsFrom({ CONTACT_TELEGRAM: "https://t.me/dogovor_ai" })[0].value).toBe("@dogovor_ai");
    expect(contactsFrom({ CONTACT_TELEGRAM: "my channel", CONTACT_PHONE: "звоните", CONTACT_EMAIL: "нет" })).toEqual([]);
  });

  it("keeps the requisites table with a placeholder until the company is set", () => {
    const rows = legalRows({});
    expect(rows.map((r) => r.label)).toEqual(["Наименование", "ИНН", "ОГРН / ОГРНИП", "Адрес"]);
    expect(rows.every((r) => r.value === "будет указано")).toBe(true);
    expect(legalRows({ LEGAL_INN: "7700000000" })[1].value).toBe("7700000000");
  });

  it("keeps the articles on unless turned off (client kept them, 03.12)", () => {
    expect(articlesEnabled({})).toBe(true);
    expect(articlesEnabled({ NEXT_PUBLIC_ARTICLES: "1" })).toBe(true);
    expect(articlesEnabled({ NEXT_PUBLIC_ARTICLES: "0" })).toBe(false);
    expect(articlesEnabled({ NEXT_PUBLIC_ARTICLES: " false " })).toBe(false);
  });

});

describe("telegramName: the link forms people paste", () => {
  it.each(["@lawyer_name", "lawyer_name", "t.me/lawyer_name", "https://t.me/lawyer_name", "https://t.me/lawyer_name/", "www.t.me/lawyer_name", "https://www.t.me/lawyer_name", "telegram.me/lawyer_name", "https://telegram.me/lawyer_name/", "http://www.telegram.me/lawyer_name", "https://t.me/lawyer_name//"])("%s", (raw) => {
    expect(telegramName(raw)).toBe("lawyer_name");
  });
  it.each(["https://t.me/lawyer_name/123", "https://example.com/lawyer_name", "t.me/ab", "t.me/joinchat/abc_def", "telegram.me/joinchat", "https://lawyer_name/"])("not a username: %s", (raw) => {
    expect(telegramName(raw)).toBeNull();
  });
});
