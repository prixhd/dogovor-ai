import { describe, expect, it } from "vitest";
import { adminHome, canSee, isStaff, type AdminSection, type Role } from "./roles";

const sections: AdminSection[] = ["overview", "users", "audit", "templates", "articles", "requests", "requisites"];
const expected: Record<Role, AdminSection[]> = {
  admin: sections,
  lawyer: ["templates"],
  editor: ["articles"],
  user: [],
};

describe("canSee", () => {
  for (const role of Object.keys(expected) as Role[]) {
    for (const s of sections) {
      const want = expected[role].includes(s);
      it(`${role} ${want ? "sees" : "does not see"} ${s}`, () => expect(canSee(role, s)).toBe(want));
    }
  }
});

describe("isStaff", () => {
  it("is false for users and unknown", () => {
    expect(isStaff("user")).toBe(false);
    expect(isStaff(undefined)).toBe(false);
  });
  it("is true for editor, lawyer, admin", () => {
    expect(isStaff("editor") && isStaff("lawyer") && isStaff("admin")).toBe(true);
  });
});

describe("adminHome", () => {
  it("leads admins to the overview", () => expect(adminHome("admin")).toBe("/admin"));
  it("leads lawyers straight to templates", () => expect(adminHome("lawyer")).toBe("/admin/templates"));
  // Articles are on by default (the client kept them, 03.12).
  it("leads editors to the articles", () => expect(adminHome("editor")).toBe("/admin/articles"));
  it("hides the admin entry for users", () => {
    expect(adminHome("user")).toBeNull();
    expect(adminHome(undefined)).toBeNull();
  });
});
