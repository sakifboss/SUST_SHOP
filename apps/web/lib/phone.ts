/**
 * Bangladeshi mobile numbers (PLAN §8, same rule as the Go API):
 * strip spaces/dashes, accept +8801…, 8801…, 01…, normalize to 01XXXXXXXXX.
 */
const BD_MOBILE = /^01[3-9][0-9]{8}$/;

export function normalizeBDPhone(input: string): string | null {
  let s = input.trim().replace(/[\s\-()]/g, "");
  if (s.startsWith("+880")) s = s.slice(3);
  else if (s.startsWith("880")) s = s.slice(2);
  return BD_MOBILE.test(s) ? s : null;
}
