/** Account roles and what each can see in the admin area. */

export type Role = "user" | "editor" | "lawyer" | "admin";
export type AdminSection = "overview" | "users" | "audit" | "templates" | "rates" | "articles";

export const roleLabels: Record<Role, string> = {
  user: "Пользователь",
  editor: "Редактор статей",
  lawyer: "Юрист",
  admin: "Администратор",
};

const access: Record<Role, AdminSection[]> = {
  admin: ["overview", "users", "audit", "templates", "rates", "articles"],
  lawyer: ["templates"],
  editor: ["articles"],
  user: [],
};

export function isStaff(role?: Role): boolean {
  return role === "editor" || role === "lawyer" || role === "admin";
}

export function canSee(role: Role, section: AdminSection): boolean {
  return access[role]?.includes(section) ?? false;
}

export const sectionPaths: Record<AdminSection, string> = {
  overview: "/admin",
  users: "/admin/users",
  audit: "/admin/audit",
  templates: "/admin/templates",
  rates: "/admin/key-rates",
  articles: "/admin/articles",
};

/** Sections whose pages exist. Articles (P10) come later. */
export const readySections: AdminSection[] = ["overview", "users", "audit", "templates", "rates", "articles"];

/** Where the "Админка" entry leads for this role, or null to hide it. */
export function adminHome(role?: Role): string | null {
  if (!role) return null;
  const s = readySections.find((x) => canSee(role, x));
  return s ? sectionPaths[s] : null;
}
