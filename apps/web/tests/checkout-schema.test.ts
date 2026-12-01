import { describe, expect, it } from "vitest";

import { normalizeBDPhone } from "@/lib/phone";
import { checkoutSchema } from "@/schemas/checkout";
import { normalizeTransactionId, paymentSchema } from "@/schemas/payment";

const valid = {
  customer_name: "  Rahim   Uddin ",
  customer_phone: "+880 1712-345678",
  shipping_address: "House 10, Road 3, Mirpur",
  district: "Dhaka",
  area: "",
  customer_note: "",
  payment_method: "BKASH",
};

function issues(input: unknown) {
  const r = checkoutSchema.safeParse(input);
  if (r.success) return {};
  return Object.fromEntries(r.error.issues.map((i) => [String(i.path[0]), i.message]));
}

describe("BD phone normalization", () => {
  it.each([
    ["01712345678", "01712345678"],
    ["+8801712345678", "01712345678"],
    ["8801712345678", "01712345678"],
    ["017-1234-5678", "01712345678"],
    [" 017 1234 5678 ", "01712345678"],
    ["+880 1912-345678", "01912345678"],
    ["(017) 12345678", "01712345678"],
  ])("%s → %s", (input, expected) => {
    expect(normalizeBDPhone(input)).toBe(expected);
  });

  it.each(["", "0171234567", "017123456789", "01212345678", "02712345678", "+91712345678", "abc", "০১৭১২৩৪৫৬৭৮"])("rejects %s", (input) => {
    expect(normalizeBDPhone(input)).toBeNull();
  });
});

describe("checkout schema", () => {
  it("accepts and normalizes a valid form", () => {
    const r = checkoutSchema.parse(valid);
    expect(r.customer_name).toBe("Rahim Uddin");
    expect(r.customer_phone).toBe("01712345678");
    expect(r.district).toBe("Dhaka");
  });

  it("returns machine codes that match the API", () => {
    expect(
      issues({ ...valid, customer_name: "A", customer_phone: "12345", shipping_address: "short", district: "Gotham", payment_method: "COD" }),
    ).toEqual({
      customer_name: "too_short",
      customer_phone: "invalid_bd_phone",
      shipping_address: "too_short",
      district: "invalid_district",
      payment_method: "invalid_choice",
    });
    expect(issues({ ...valid, customer_phone: "  " })).toEqual({ customer_phone: "required" });
    expect(issues({ ...valid, customer_note: "x".repeat(501) })).toEqual({ customer_note: "too_long" });
    expect(issues({ ...valid, district: "dhaka" })).toEqual({ district: "invalid_district" });
  });
});

describe("payment schema", () => {
  const base = { transaction_id: " 8n7a 6b5c4d ", sender_phone: "01912345678", amount: "1,090.50" };

  it("normalizes TrxID, phone and converts taka to integer paisa", () => {
    const r = paymentSchema.parse(base);
    expect(r).toMatchObject({ transaction_id: "8N7A6B5C4D", sender_phone: "01912345678", amount: 109050 });
    expect(normalizeTransactionId("ab c")).toBe("ABC");
  });

  it.each([
    [{ transaction_id: "abc" }, "transaction_id", "invalid_transaction_id"],
    [{ transaction_id: "TRX-12345" }, "transaction_id", "invalid_transaction_id"],
    [{ transaction_id: "" }, "transaction_id", "required"],
    [{ sender_phone: "123" }, "sender_phone", "invalid_bd_phone"],
    [{ amount: "0" }, "amount", "too_small"],
    [{ amount: "12.345" }, "amount", "invalid_amount"],
    [{ amount: "-5" }, "amount", "invalid_amount"],
    [{ amount: "" }, "amount", "required"],
  ])("rejects %o", (patch, field, code) => {
    const r = paymentSchema.safeParse({ ...base, ...patch });
    expect(r.success).toBe(false);
    if (!r.success) expect(r.error.issues.find((i) => i.path[0] === field)?.message).toBe(code);
  });

  it("checks the optional screenshot type and size", () => {
    const ok = new File(["x"], "p.png", { type: "image/png" });
    expect(paymentSchema.safeParse({ ...base, screenshot: ok }).success).toBe(true);
    const pdf = new File(["x"], "p.pdf", { type: "application/pdf" });
    expect(paymentSchema.safeParse({ ...base, screenshot: pdf }).error?.issues[0]?.message).toBe("file_type");
    const big = new File([new Uint8Array(5 * 1024 * 1024 + 1)], "big.jpg", { type: "image/jpeg" });
    expect(paymentSchema.safeParse({ ...base, screenshot: big }).error?.issues[0]?.message).toBe("file_size");
  });
});
