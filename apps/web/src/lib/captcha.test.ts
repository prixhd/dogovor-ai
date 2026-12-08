import { describe, expect, it } from "vitest";
import { parseCaptchaConfig } from "./captcha";

describe("parseCaptchaConfig", () => {
  it("takes a plain key and refuses anything else", () => {
    expect(parseCaptchaConfig({ siteKey: "ysc1_abcDEF-123" })).toBe("ysc1_abcDEF-123");
    expect(parseCaptchaConfig({ siteKey: "" })).toBe("");
    expect(parseCaptchaConfig({ siteKey: "a\"><script>" })).toBe("");
    expect(parseCaptchaConfig({ siteKey: 5 })).toBe("");
    expect(parseCaptchaConfig(null)).toBe("");
  });
});
