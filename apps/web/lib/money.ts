/**
 * Money helpers. All amounts are integer paisa (৳1 = 100 paisa).
 * Never use floating point for money math: these helpers only use integer
 * arithmetic and string handling.
 */

export const TAKA_SIGN = "৳";

function assertPaisa(paisa: number): void {
  if (!Number.isSafeInteger(paisa)) {
    throw new TypeError(`money: expected integer paisa, got ${paisa}`);
  }
}

function groupThousands(digits: string): string {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
}

/** 125050 → "৳1,250.50"; -500 → "-৳5.00". */
export function formatPaisa(paisa: number): string {
  assertPaisa(paisa);
  const negative = paisa < 0;
  const abs = Math.abs(paisa);
  const taka = Math.floor(abs / 100);
  const rest = abs % 100;
  const text = `${TAKA_SIGN}${groupThousands(String(taka))}.${String(rest).padStart(2, "0")}`;
  return negative ? `-${text}` : text;
}

/**
 * Parses a taka amount typed by a person ("1250", "1,250.5", "1250.50") into
 * integer paisa. Returns null for anything invalid: negatives, more than two
 * decimals, letters, empty input, or values above Number.MAX_SAFE_INTEGER.
 */
export function takaToPaisa(input: string): number | null {
  const s = input.trim().replace(/,/g, "");
  const m = /^(\d+)(?:\.(\d{1,2}))?$/.exec(s);
  if (!m) return null;
  const takaPart = m[1] ?? "";
  const fraction = (m[2] ?? "").padEnd(2, "0");
  const digits = `${takaPart}${fraction}`.replace(/^0+(?=\d)/, "");
  const value = Number(digits);
  if (!Number.isSafeInteger(value)) return null;
  return value;
}

/** 125050 → "1250.50" (for prefilling inputs). */
export function paisaToTakaInput(paisa: number): string {
  assertPaisa(paisa);
  const sign = paisa < 0 ? "-" : "";
  const abs = Math.abs(paisa);
  return `${sign}${Math.floor(abs / 100)}.${String(abs % 100).padStart(2, "0")}`;
}

/**
 * Whole-number discount percent, rounded down so we never overstate a discount.
 * (1000, 750) → 25. Returns 0 when there is no valid sale price.
 */
export function discountPercent(regularPaisa: number, salePaisa: number | null | undefined): number {
  assertPaisa(regularPaisa);
  if (salePaisa == null) return 0;
  assertPaisa(salePaisa);
  if (regularPaisa <= 0 || salePaisa <= 0 || salePaisa >= regularPaisa) return 0;
  return Math.floor(((regularPaisa - salePaisa) * 100) / regularPaisa);
}

/** Price actually charged: sale price when valid, otherwise the regular price. */
export function effectivePrice(regularPaisa: number, salePaisa: number | null | undefined): number {
  return salePaisa != null && salePaisa > 0 && salePaisa < regularPaisa ? salePaisa : regularPaisa;
}
