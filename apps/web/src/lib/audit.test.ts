import { describe, expect, it } from "vitest";
import { actionLabel, describeEntry } from "./audit";

// Every action the API writes to the journal (grep AddAudit/logAudit/confirmSession).
const serverActions = [
  "user.role", "user.role.cli", "user.block", "user.unblock", "user.yandex_linked", "user.yandex_takeover",
  "key_rate.set", "key_rate.delete",
  "article.create", "article.save", "article.publish", "article.unpublish", "article.delete", "upload",
  "template.create", "template.duplicate", "template.save", "template.status", "template.publish", "template.unpublish",
  "mfa.enable", "mfa.verify", "mfa.fail", "mfa.backup_used", "mfa.backup_regenerate", "mfa.reset", "mfa.reset.cli",
];

const entry = (action: string, details: Record<string, string> = {}, target = "") => ({ action, details, target });

describe("journal labels", () => {
  it("names every server action in Russian, never the raw code", () => {
    for (const a of serverActions) {
      const label = actionLabel(a);
      expect(label, a).not.toBe(a);
      expect(label, a).toMatch(/[А-Яа-яЁё]/);
    }
  });

  it("shows an unknown action as is, so nothing disappears", () => {
    expect(actionLabel("something.new")).toBe("something.new");
  });

  it("describes template versions and review status", () => {
    expect(describeEntry(entry("template.save", { version: "3" }, "arenda"))).toBe("arenda, версия 3");
    expect(describeEntry(entry("template.status", { version: "3", status: "reviewed" }, "arenda"))).toBe("arenda, версия 3: проверено юристом");
    expect(describeEntry(entry("template.status", { version: "2", status: "review" }, "arenda"))).toBe("arenda, версия 2: на проверке");
    expect(describeEntry(entry("template.publish", { version: "4" }, "arenda"))).toBe("arenda, версия 4");
    expect(describeEntry(entry("template.duplicate", { from: "arenda" }, "arenda-garazha"))).toBe("arenda-garazha из arenda");
  });

  it("describes 2FA events without codes or secrets", () => {
    expect(describeEntry(entry("mfa.fail", { kind: "backup" }))).toBe("резервный код");
    expect(describeEntry(entry("mfa.fail", { kind: "totp" }))).toBe("код из приложения");
    expect(describeEntry(entry("mfa.backup_used", { left: "7" }))).toBe("осталось кодов: 7");
  });

  it("keeps role and key-rate descriptions", () => {
    expect(describeEntry(entry("user.role", { from: "user", to: "lawyer" }))).toBe("Пользователь → Юрист");
    expect(describeEntry(entry("key_rate.set", { rate: "16", previous: "17" }, "2026-12-01"))).toMatch(/17.*→.*16.*01\.12\.2026/);
  });
});
