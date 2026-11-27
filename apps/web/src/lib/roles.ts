/** Account roles and what each can see in the admin area. */

export type Role = "user" | "editor" | "lawyer" | "admin";
export type AdminSection = "overview" | "users" | "audit" | "templates" | "articles";

export const roleLabels: Record<Role, string> = {
  user: "Пользователь",
  editor: "Редактор статей",
  lawyer: "Юрист",
  admin: "Администратор",
};

const access: Record<Role, AdminSection[]> = {
  admin: ["overview", "users", "audit", "templates", "articles"],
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
