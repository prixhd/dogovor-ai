/** Staff two-factor sign-in: API shapes and small helpers. */

export type MfaStatus = { enrolled: boolean; verified: boolean; backupLeft: number };
export type MfaSetup = { secret: string; url: string };

/** Fired on window when an admin API call needs the second factor. */
export const MFA_REQUIRED_EVENT = "mfa-required";

export function formatBackupCode(code: string): string {
  return `${code.slice(0, 5)}-${code.slice(5)}`;
}

/** Plain-text file the person keeps somewhere safe. */
export function backupCodesText(codes: string[], email: string): string {
  return [
    "Резервные коды договор.ai",
    `Аккаунт: ${email}`,
    "Каждый код можно использовать один раз, если телефона с приложением нет под рукой.",
    "",
    ...codes.map(formatBackupCode),
    "",
  ].join("\n");
}
