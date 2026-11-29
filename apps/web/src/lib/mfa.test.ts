import { afterEach, describe, expect, it, vi } from "vitest";
import { api, ApiError } from "./api";
import { MFA_REQUIRED_EVENT, backupCodesText, formatBackupCode } from "./mfa";

describe("backup codes", () => {
  it("groups a code in two halves", () => {
    expect(formatBackupCode("ABCDEFGHIJ")).toBe("ABCDE-FGHIJ");
  });

  it("renders a downloadable list, one code per line", () => {
    const text = backupCodesText(["ABCDEFGHIJ", "KLMNOPQRST"], "a@b.ru");
    const lines = text.split("\n");
    expect(lines[0]).toBe("Резервные коды договор.ai");
    expect(text).toContain("a@b.ru");
    expect(lines).toContain("ABCDE-FGHIJ");
    expect(lines).toContain("KLMNO-PQRST");
    expect(text).toContain("Каждый код можно использовать один раз");
  });
});

describe("api wrapper and the second factor", () => {
  afterEach(() => vi.unstubAllGlobals());

  function respond(status: number, body: object) {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } })));
  }

  it("announces mfa_required so the admin shell can show the code screen", async () => {
    const target = new EventTarget();
    const seen: unknown[] = [];
    target.addEventListener(MFA_REQUIRED_EVENT, (e) => seen.push((e as CustomEvent).detail));
    vi.stubGlobal("window", target);
    respond(403, { error: "mfa_required", message: "Подтвердите", enrolled: true });
    await expect(api("/admin/users")).rejects.toBeInstanceOf(ApiError);
    expect(seen).toEqual([{ enrolled: true }]);
  });

  it("stays quiet on other errors", async () => {
    const target = new EventTarget();
    const seen: unknown[] = [];
    target.addEventListener(MFA_REQUIRED_EVENT, () => seen.push(1));
    vi.stubGlobal("window", target);
    respond(403, { error: "forbidden", message: "Нет доступа" });
    await expect(api("/admin/users")).rejects.toBeInstanceOf(ApiError);
    expect(seen).toEqual([]);
  });
});
