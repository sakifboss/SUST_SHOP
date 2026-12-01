import { z } from "zod";

import { takaToPaisa } from "@/lib/money";

/** Taka text ("1250.50") → integer paisa (125050). Integer/string math only, max 2 decimals. */
const takaField = (required: boolean) =>
  z
    .string()
    .trim()
    .transform((s, ctx) => {
      if (s === "") {
        if (required) ctx.addIssue({ code: "custom", message: "Enter a price." });
        return null;
      }
      const paisa = takaToPaisa(s);
      if (paisa === null) {
        ctx.addIssue({ code: "custom", message: "Use a number with at most 2 decimals, e.g. 1250.50" });
        return z.NEVER;
      }
      if (paisa <= 0) {
        ctx.addIssue({ code: "custom", message: "The price must be more than 0." });
        return z.NEVER;
      }
      return paisa;
    });

const intField = (min: number, max: number, label: string) =>
  z
    .string()
    .trim()
    .regex(/^\d+$/, `${label} must be a whole number.`)
    .transform(Number)
    .refine((n) => n >= min && n <= max, `${label} must be between ${min} and ${max}.`);

export const productSchema = z
  .object({
    category_id: z.string().min(1, "Choose a category."),
    name: z.string().trim().min(1, "Enter a name.").max(200),
    slug: z
      .string()
      .trim()
      .max(120)
      .regex(/^([a-z0-9]+(-[a-z0-9]+)*)?$/, "Lowercase letters, numbers and dashes only."),
    sku: z.string().trim().max(64),
    short_description: z.string().trim().max(500),
    description: z.string().trim().max(20000),
    regular_price: takaField(true),
    sale_price: takaField(false),
    stock_quantity: intField(0, 1_000_000, "Stock"),
    low_stock_threshold: intField(0, 100_000, "Threshold"),
    is_active: z.boolean(),
    is_featured: z.boolean(),
  })
  .superRefine((v, ctx) => {
    if (v.sale_price !== null && v.regular_price !== null && v.sale_price >= v.regular_price) {
      ctx.addIssue({ code: "custom", path: ["sale_price"], message: "Sale price must be lower than the regular price." });
    }
  });

export type ProductFormInput = z.input<typeof productSchema>;
export type ProductFormValues = z.output<typeof productSchema>;

/** Builds the API body. stock_quantity is only sent on create (PUT rejects it). */
export function toProductRequest(v: ProductFormValues, create: boolean) {
  const opt = (s: string) => (s === "" ? null : s);
  return {
    category_id: Number(v.category_id),
    name: v.name,
    slug: opt(v.slug),
    sku: opt(v.sku),
    short_description: opt(v.short_description),
    description: opt(v.description),
    regular_price_paisa: v.regular_price,
    sale_price_paisa: v.sale_price,
    low_stock_threshold: v.low_stock_threshold,
    is_active: v.is_active,
    is_featured: v.is_featured,
    ...(create ? { stock_quantity: v.stock_quantity } : {}),
  };
}
