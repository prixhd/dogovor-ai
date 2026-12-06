/** Journal (admin audit) entries: Russian names and short descriptions. */
import { formatDate, formatRate } from "@/lib/calc";
import { roleLabels, type Role } from "@/lib/roles";

/** Details come from the API as JSON: text, numbers or true/false. */
export type AuditEntry = { action: string; target: string; targetEmail?: string; details: Record<string, unknown> };

const labels: Record<string, string> = {
  "user.role": "Смена роли",
  "user.role.cli": "Роль через консоль",
  "user.block": "Блокировка",
  "user.unblock": "Разблокировка",
  "user.yandex_linked": "Привязан Яндекс ID",
  "user.yandex_takeover": "Аккаунт забран через Яндекс ID",
  "key_rate.set": "Ключевая ставка",
  "key_rate.delete": "Удаление ставки",
  "article.create": "Новая статья",
  "article.save": "Статья сохранена",
  "article.publish": "Статья опубликована",
  "article.unpublish": "Статья снята",
  "article.delete": "Статья удалена",
  upload: "Загрузка картинки",
  "template.create": "Новый шаблон",
  "template.duplicate": "Копия шаблона",
  "template.save": "Версия шаблона сохранена",
  "template.status": "Статус шаблона",
  "template.publish": "Шаблон опубликован",
  "template.unpublish": "Шаблон снят",
  "mfa.enable": "2FA подключена",
  "mfa.verify": "Вход в админку по коду",
  "mfa.fail": "Неверный код 2FA",
  "mfa.backup_used": "Вход по резервному коду",
  "mfa.backup_regenerate": "Новые резервные коды",
  "mfa.reset": "Сброс 2FA",
  "mfa.reset.cli": "Сброс 2FA через консоль",
  "lawyer_request.view": "Обращение открыто",
  "lawyer_request.reply": "Ответ на обращение",
  "lawyer_request.status": "Статус обращения",
  "lawyer_request.delete": "Обращение удалено пользователем",
  "duty_requisites.confirm": "Реквизиты пошлины приняты",
  "duty_rates.confirm": "Ставки пошлины применены",
};

const tplStatus: Record<string, string> = { draft: "черновик", review: "на проверке", reviewed: "проверено юристом" };
const failKind: Record<string, string> = {
  totp: "код из приложения",
  backup: "резервный код",
  enable: "при подключении",
  regenerate: "при выпуске новых кодов",
};

/** Russian name of an action; an unknown one is shown as is. */
export function actionLabel(action: string): string {
  return labels[action] ?? action;
}

const role = (r?: string) => (r && r in roleLabels ? roleLabels[r as Role] : (r ?? ""));

/** The «Изменение» column: what exactly changed, without codes or secrets. */
export function describeEntry(e: AuditEntry): string {
  const d: Record<string, string> = Object.fromEntries(Object.entries(e.details ?? {}).map(([k, v]) => [k, String(v)]));
  // The «Объект» column already names the template: here only what changed.
  const version = d.version ? `версия ${d.version}` : "";
  switch (e.action) {
    case "user.role":
      return `${role(d.from)} → ${role(d.to)}`;
    case "user.role.cli":
      return `→ ${role(d.to)}`;
    case "key_rate.set":
      return `${d.previous ? `${formatRate(d.previous)} → ` : ""}${formatRate(d.rate)} с ${formatDate(e.target)}`;
    case "key_rate.delete":
      return `${d.rate ? formatRate(d.rate) : ""} с ${formatDate(e.target)}`;
    case "template.save":
      return version;
    case "template.publish":
      return d.unreviewed === "true" ? `${version}, без проверки юриста` : version;
    case "template.status":
      return `${version}: ${tplStatus[d.status] ?? d.status}`;
    case "template.duplicate":
      return d.from ? `копия ${d.from}` : "";
    case "mfa.fail":
      return failKind[d.kind] ?? "";
    case "mfa.backup_used":
      return d.left !== undefined ? `осталось кодов: ${d.left}` : "";
    default:
      return "";
  }
}

/** The «Объект» column: whom or what the action was about. */
export function entryObject(e: AuditEntry): string {
  if (e.targetEmail) return e.targetEmail;
  if (e.action.startsWith("key_rate.")) return formatDate(e.target);
  return e.target;
}
