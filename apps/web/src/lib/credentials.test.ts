import { describe, expect, it } from "vitest";
import { nameError, passwordError } from "./credentials";

describe("passwordError", () => {
  it.each([
    ["", false],
    ["a".repeat(7), false],
    ["a".repeat(8), true],
    ["a".repeat(9), true],
    ["a".repeat(127), true],
    ["a".repeat(128), true],
    ["a".repeat(129), false],
    ["ж".repeat(7), false],
    ["ж".repeat(8), true],
    ["🔐".repeat(8), true], // 16 UTF-16 units, 8 characters
    ["🔐".repeat(7), false],
    ["🔐".repeat(128), true],
    ["🔐".repeat(129), false],
    [" ".repeat(8), true], // spaces are allowed, as on the server
  ])("%j → ok: %s", (pw, ok) => {
    expect(passwordError(pw) === null).toBe(ok);
  });

  it("names the limit in Russian", () => {
    expect(passwordError("short")).toBe("Пароль должен быть не короче 8 символов");
    expect(passwordError("a".repeat(129))).toMatch(/не больше 128/);
  });
});

describe("nameError", () => {
  it.each([
    ["", true],
    ["Я".repeat(100), true],
    ["Я".repeat(101), false],
    ["👩‍⚖️".repeat(25), true], // 4 code points each: 100
    ["👩‍⚖️".repeat(26), false],
  ])("%j → ok: %s", (name, ok) => {
    expect(nameError(name) === null).toBe(ok);
  });
});
