const USERNAME_RE = /^[A-Za-z0-9._-]{3,32}$/;
const ACCOUNT_EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
const RECIPIENT_EMAIL_RE = /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/;

export function isValidUsername(username: string): boolean {
  return USERNAME_RE.test(username.trim());
}

export function isValidEmail(email: string): boolean {
  return ACCOUNT_EMAIL_RE.test(email.trim());
}

export function isValidRecipientEmail(email: string): boolean {
  return RECIPIENT_EMAIL_RE.test(email.trim());
}
