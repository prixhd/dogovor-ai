import { articlesEnabled } from "./siteInfo";
/** Account roles and what each can see in the admin area. */

export type Role = "user" | "editor" | "lawyer" | "admin";
export type AdminSection = "overview" | "users" | "audit" | "templates" | "rates" | "articles" | "requests" | "requisites";

export const roleLabels: Record<Role, string> = {
  user: "Пользователь",
  editor: "Редактор статей",
  lawyer: "Юрист",
  admin: "Администратор",
};

const access: Record<Role, AdminSection[]> = {
  admin: ["overview", "users", "audit", "templates", "rates", "articles", "requests", "requisites"],
  lawyer: ["templates", "requests"],
  editor: ["articles"],
  user: [],
};

export function isStaff(role?: Role): boolean {
  return role === "editor" || role === "lawyer" || role === "admin";
}

/** Requests of every topic (with the topic filter): admins. A lawyer sees
 *  only requests to the lawyer; the server limits the list the same way. */
export function seesAllTopics(role?: Role): boolean {
  return role === "admin";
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
  requests: "/admin/lawyer",
  requisites: "/admin/duty-requisites",
};

/** Sections whose pages are on. Articles can be turned off with
 *  NEXT_PUBLIC_ARTICLES=0: then editors have no admin home and the article
 *  pages answer «not found», like the public ones. */
export const readySections: AdminSection[] = ["overview", "users", "audit", "templates", "rates", "requests", "requisites", ...(articlesEnabled() ? (["articles"] as const) : [])];

/** Where the "Админка" entry leads for this role, or null to hide it. */
export function adminHome(role?: Role): string | null {
  if (!role) return null;
  const s = readySections.find((x) => canSee(role, x));
  return s ? sectionPaths[s] : null;
}
