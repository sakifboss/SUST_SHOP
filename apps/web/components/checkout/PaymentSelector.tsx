"use client";

import { useTranslations } from "next-intl";

import { Label } from "@/components/ui/label";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { cn } from "@/lib/utils";
import type { PaymentAccount, PaymentMethod } from "@/types/api";

const BRAND: Record<PaymentMethod, string> = { BKASH: "text-[#E2136E]", NAGAD: "text-[#EC1C24]" };

/** Radio list of the enabled manual payment methods only. */
export function PaymentSelector({
  methods,
  value,
  onChange,
  invalid,
}: {
  methods: PaymentAccount[];
  value: PaymentMethod | undefined;
  onChange: (m: PaymentMethod) => void;
  invalid?: boolean;
}) {
  const tm = useTranslations("methods");
  const ta = useTranslations("accountTypes");
  return (
    <RadioGroup value={value ?? ""} onValueChange={(v) => onChange(v as PaymentMethod)} className="grid gap-3 sm:grid-cols-2" aria-invalid={invalid}>
      {methods.map((m) => (
        <Label
          key={m.method}
          htmlFor={`pm-${m.method}`}
          className={cn(
            "flex cursor-pointer items-center gap-3 rounded-lg border p-4 font-normal hover:bg-accent has-[[data-state=checked]]:border-primary has-[[data-state=checked]]:bg-primary/5",
            invalid && "border-destructive",
          )}
        >
          <RadioGroupItem value={m.method} id={`pm-${m.method}`} />
          <span className="flex flex-col">
            <span className={cn("text-base font-bold", BRAND[m.method])}>{tm(m.method)}</span>
            <span className="text-xs text-muted-foreground">
              {ta(m.account_type)} · {m.number}
            </span>
          </span>
        </Label>
      ))}
    </RadioGroup>
  );
}
