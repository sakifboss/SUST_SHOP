"use client";

import { Minus, Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { MAX_QUANTITY } from "@/stores/cart";

interface QuantitySelectorProps {
  value: number;
  onChange: (value: number) => void;
  /** Upper limit (e.g. stock). Never above 100. */
  max?: number;
  min?: number;
  disabled?: boolean;
  size?: "sm" | "md";
  className?: string;
}

export function QuantitySelector({ value, onChange, max = MAX_QUANTITY, min = 1, disabled, size = "md", className }: QuantitySelectorProps) {
  const t = useTranslations("product");
  const limit = Math.max(min, Math.min(max, MAX_QUANTITY));
  // While typing, keep a draft; it resets whenever the committed value changes.
  const [draft, setDraft] = useState<{ base: number; text: string } | null>(null);
  const text = draft && draft.base === value ? draft.text : String(value);

  const clamp = (n: number) => Math.min(Math.max(Number.isFinite(n) ? Math.floor(n) : min, min), limit);
  const commit = (raw: string) => {
    const next = clamp(Number.parseInt(raw, 10));
    setDraft(null);
    if (next !== value) onChange(next);
  };

  const btn = size === "sm" ? "size-8" : "size-10";
  return (
    <div className={cn("inline-flex items-center rounded-md border bg-background", className)} role="group" aria-label={t("quantity")}>
      <Button
        type="button"
        variant="ghost"
        className={cn(btn, "rounded-r-none")}
        onClick={() => onChange(clamp(value - 1))}
        disabled={disabled || value <= min}
        aria-label={t("decrease")}
      >
        <Minus className="size-4" />
      </Button>
      <input
        type="text"
        inputMode="numeric"
        aria-label={t("quantity")}
        className={cn("w-12 bg-transparent text-center tabular-nums outline-none", size === "sm" ? "h-8 text-sm" : "h-10")}
        value={text}
        disabled={disabled}
        onChange={(e) => setDraft({ base: value, text: e.target.value.replace(/\D/g, "").slice(0, 3) })}
        onBlur={(e) => commit(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") commit(e.currentTarget.value);
        }}
      />
      <Button
        type="button"
        variant="ghost"
        className={cn(btn, "rounded-l-none")}
        onClick={() => onChange(clamp(value + 1))}
        disabled={disabled || value >= limit}
        aria-label={t("increase")}
      >
        <Plus className="size-4" />
      </Button>
    </div>
  );
}
