import { randomUUID } from "node:crypto";
import { readFile } from "node:fs/promises";
import { confirmEmail, expect, signUpApi, test } from "./fixtures";

for (const format of ["DOCX", "PDF"] as const) {
  test(`warns before exporting an incomplete ${format} questionnaire`, async ({ page }) => {
    const email = `export-${randomUUID()}@example.test`;
    await signUpApi(page, email, "e2e-export-password");
    await confirmEmail(page, email);
    await page.goto("/c/trudovoy-dogovor");
    const dialog = page.getByRole("dialog", { name: "Не заполнены обязательные поля" });
    const openExport = async () => {
      if (format === "PDF") {
        await page.getByRole("button", { name: "Другие форматы" }).click();
        await page.getByRole("button", { name: "Скачать PDF", exact: true }).click();
      } else {
        await page.getByRole("button", { name: "Скачать .docx" }).first().click();
      }
    };
    await openExport();
    await expect(dialog.getByText(/^Номер договора/)).toBeVisible();
    await expect(dialog.getByText(/^Город/)).toHaveCount(0);
    await expect(dialog.getByText(/^Дата окончания/)).toHaveCount(0);
    await dialog.getByRole("button", { name: "Перейти к заполнению" }).click();
    await expect(dialog).toBeHidden();
    const number = page.getByLabel("Номер договора");
    await expect(number).toBeFocused();
    await number.fill("42");

    await openExport();
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText(/^Номер договора/)).toHaveCount(0);
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      dialog.getByRole("button", { name: `Скачать бланк ${format}` }).click(),
    ]);
    expect(download.suggestedFilename()).toMatch(new RegExp(`\\.${format.toLowerCase()}$`));
    const bytes = await readFile(await download.path());
    expect(bytes.subarray(0, format === "PDF" ? 5 : 2).toString()).toBe(format === "PDF" ? "%PDF-" : "PK");
  });
}
