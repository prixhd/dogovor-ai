import { describe, expect, it } from "vitest";
import { courtInvoiceUrl, fillPurpose } from "./dutySlip";

// The courts' own purpose texts (seeded in 00020_duty_requisites.sql).
const mo =
  "Государственная пошлина за рассмотрение иска в Арбитражном суде Московской области/заявления в Арбитражном суде Московской области к (наименование ответчика/заинтересованного лица) о (предмет спора) по делу (№ дела указывается если осуществляется доплата государственной пошлины)";
const msk = "Государственная пошлина за рассмотрение иска в Арбитражном суде города Москвы";

describe("courtInvoiceUrl", () => {
  it("passes the duty and the claim price as the court's calculator does", () => {
    expect(courtInvoiceUrl("mo", 55000, 1000000)).toBe("https://asmo.arbitr.ru/process/duty/invoice?gp=55000&sum=1000000");
    expect(courtInvoiceUrl("msk", 15000, null)).toBe("https://msk.arbitr.ru/process/duty/invoice?gp=15000");
  });
});

describe("fillPurpose", () => {
  it("puts the defendant and the subject in place of the brackets", () => {
    const p = fillPurpose(mo, { defendant: "ООО «Ромашка»", subject: "взыскании долга" });
    expect(p).toContain("к ООО «Ромашка» о взыскании долга");
    expect(p).not.toContain("(");
  });
  it("drops an empty bracket together with its preposition", () => {
    expect(fillPurpose(mo, {})).toBe(
      "Государственная пошлина за рассмотрение иска в Арбитражном суде Московской области/заявления в Арбитражном суде Московской области",
    );
    expect(fillPurpose(mo, { caseNo: " А41-123/2026 " })).toMatch(/области по делу А41-123\/2026$/);
  });
  it("leaves a text without brackets as it is", () => {
    expect(fillPurpose(msk, { defendant: "ООО «Ромашка»" })).toBe(msk);
  });
});
