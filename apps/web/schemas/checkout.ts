import { z } from "zod";

import { DISTRICTS } from "@/lib/districts";
import { normalizeBDPhone } from "@/lib/phone";

/** Validates and normalizes a BD mobile number (error code "invalid_bd_phone"). */
export const bdPhone = z
  .string()
  .trim()
  .min(1, "required")
  .transform((s, ctx) => {
    const phone = normalizeBDPhone(s);
    if (!phone) {
      ctx.addIssue({ code: "custom", message: "invalid_bd_phone" });
      return z.NEVER;
    }
    return phone;
  });

/**
 * Checkout form schema. Error messages are machine codes (translated in the UI
 * under "validation.*"), matching the API's field codes.
 */
export const checkoutSchema = z.object({
  customer_name: z
    .string()
    .transform((s) => s.trim().replace(/\s+/g, " "))
    .pipe(z.string().min(2, "too_short").max(100, "too_long")),
  customer_phone: bdPhone,
  shipping_address: z.string().trim().min(10, "too_short").max(500, "too_long"),
  district: z.enum(DISTRICTS, { message: "invalid_district" }),
  area: z.string().trim().max(100, "too_long").optional(),
  customer_note: z.string().trim().max(500, "too_long").optional(),
  payment_method: z.enum(["BKASH", "NAGAD"], { message: "invalid_choice" }),
});

export type CheckoutInput = z.input<typeof checkoutSchema>;
export type CheckoutValues = z.output<typeof checkoutSchema>;
