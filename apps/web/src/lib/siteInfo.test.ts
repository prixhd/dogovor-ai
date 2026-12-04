import { describe, expect, it } from "vitest";
import { articlesEnabled, contactsFrom, lawyerFrom, legalRows } from "./siteInfo";

describe("site info from the environment", () => {
  it("shows no contacts until at least one is set", () => {
    expect(contactsFrom({})).toEqual([]);
    expect(contactsFrom({ CONTACT_EMAIL: "  " })).toEqual([]);
  });

  it("lists the contacts that are set, with links", () => {
    const c = contactsFrom({ CONTACT_EMAIL: "help@example.ru", CONTACT_PHONE: "+7 900 000-00-00", CONTACT_TELEGRAM: "@dogovor_ai" });
    expect(c).toEqual([
      { label: "Почта", value: "help@example.ru", href: "mailto:help@example.ru" },
      { label: "Телефон", value: "+7 900 000-00-00", href: "tel:+79000000000" },
      { label: "Telegram", value: "@dogovor_ai", href: "https://t.me/dogovor_ai" },
    ]);
  });

  it("normalises a Telegram link and skips values that cannot be links", () => {
    expect(contactsFrom({ CONTACT_TELEGRAM: "https://t.me/dogovor_ai" })[0].href).toBe("https://t.me/dogovor_ai");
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

  it("takes the lawyer's Telegram in any usual form", () => {
    for (const raw of ["@lawyer_one", "t.me/lawyer_one", "https://t.me/lawyer_one", " lawyer_one "]) {
      expect(lawyerFrom({ LAWYER_TELEGRAM: raw })).toEqual({ label: "Юрист", value: "@lawyer_one", href: "https://t.me/lawyer_one" });
    }
  });

  it("has no lawyer until a valid Telegram name is set", () => {
    for (const raw of [undefined, "", "  ", "ab", "https://evil.example/x", "my lawyer"]) {
      expect(lawyerFrom({ LAWYER_TELEGRAM: raw })).toBeNull();
    }
  });

  it("adds the lawyer as the last contact", () => {
    expect(contactsFrom({ LAWYER_TELEGRAM: "@lawyer_one" })).toEqual([{ label: "Юрист", value: "@lawyer_one", href: "https://t.me/lawyer_one" }]);
    expect(contactsFrom({ CONTACT_PHONE: "+7 900 000-00-00", LAWYER_TELEGRAM: "@lawyer_one" }).map((c) => c.label)).toEqual(["Телефон", "Юрист"]);
  });
});
