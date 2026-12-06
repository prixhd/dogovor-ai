/**
 * Sign-up rules checked in the browser before sending; the server checks the
 * same (auth.CheckPasswordPolicy, register). Lengths count characters (code
 * points), as Go counts runes: «ж» and «🔐» are one each.
 */
export const PASSWORD_MIN = 8;
export const PASSWORD_MAX = 128;
export const NAME_MAX = 100;

const chars = (s: string) => [...s].length;

/** What is wrong with a new password, or null. Spaces count: no trimming. */
export function passwordError(pw: string): string | null {
  const n = chars(pw);
  if (n < PASSWORD_MIN) return `Пароль должен быть не короче ${PASSWORD_MIN} символов`;
  if (n > PASSWORD_MAX) return `Пароль слишком длинный: не больше ${PASSWORD_MAX} символов`;
  return null;
}

/** What is wrong with the display name, or null. */
export function nameError(name: string): string | null {
  return chars(name) > NAME_MAX ? `Слишком длинное имя: не больше ${NAME_MAX} символов` : null;
}
