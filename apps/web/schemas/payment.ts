import { z } from "zod";

import { takaToPaisa } from "@/lib/money";

import { bdPhone } from "./checkout";

export const MAX_SCREENSHOT_BYTES = 5 * 1024 * 1024;
export const SCREENSHOT_TYPES = ["image/jpeg", "image/png", "image/webp"] as const;

/** Same rule as the API: remove spaces and uppercase. */
export function normalizeTransactionId(s: string): string {
  return s.replace(/\s+/g, "").toUpperCase();
}

export const paymentSchema = z.object({
  transaction_id: z
    .string()
    .transform(normalizeTransactionId)
    .pipe(z.string().min(1, "required").regex(/^[A-Z0-9]{6,20}$/, "invalid_transaction_id")),
  sender_phone: bdPhone,
  /** Typed in taka ("1090.50"), converted to integer paisa without floats. */
  amount: z
    .string()
    .trim()
    .min(1, "required")
    .transform((s, ctx) => {
      const paisa = takaToPaisa(s);
      if (paisa === null) {
        ctx.addIssue({ code: "custom", message: "invalid_amount" });
        return z.NEVER;
      }
      if (paisa <= 0) {
        ctx.addIssue({ code: "custom", message: "too_small" });
        return z.NEVER;
      }
      return paisa;
    }),
  screenshot: z
    .custom<File | undefined>((v) => v === undefined || v instanceof File, "invalid")
    .refine((f) => !f || (SCREENSHOT_TYPES as readonly string[]).includes(f.type), "file_type")
    .refine((f) => !f || f.size <= MAX_SCREENSHOT_BYTES, "file_size")
    .optional(),
});

export type PaymentInput = z.input<typeof paymentSchema>;
export type PaymentValues = z.output<typeof paymentSchema>;
