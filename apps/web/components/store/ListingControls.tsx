"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";
import { useTransition } from "react";

import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import type { ProductSort } from "@/types/api";

const SORTS: { value: ProductSort; key: "sortNewest" | "sortPriceAsc" | "sortPriceDesc" | "sortBestSelling" }[] = [
  { value: "newest", key: "sortNewest" },
  { value: "best_selling", key: "sortBestSelling" },
  { value: "price_asc", key: "sortPriceAsc" },
  { value: "price_desc", key: "sortPriceDesc" },
];

/** Sort + "on sale" controls. They update the URL (page resets to 1), so results stay shareable. */
export function ListingControls({ sort, onSale }: { sort: ProductSort; onSale: boolean }) {
  const t = useTranslations("listing");
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();
  const [pending, startTransition] = useTransition();

  const update = (key: string, value: string | null) => {
    const next = new URLSearchParams(params.toString());
    if (value) next.set(key, value);
    else next.delete(key);
    next.delete("page");
    const qs = next.toString();
    startTransition(() => router.push(qs ? `${pathname}?${qs}` : pathname));
  };

  return (
    <div className="flex flex-wrap items-center gap-4" aria-busy={pending}>
      <div className="flex items-center gap-2">
        <Checkbox id="on-sale" checked={onSale} onCheckedChange={(v) => update("on_sale", v === true ? "true" : null)} />
        <Label htmlFor="on-sale">{t("onSale")}</Label>
      </div>
      <div className="flex items-center gap-2">
        <Label htmlFor="sort" className="text-muted-foreground">
          {t("sort")}
        </Label>
        <Select value={sort} onValueChange={(v) => update("sort", v === "newest" ? null : v)}>
          <SelectTrigger id="sort" className="w-48">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {SORTS.map((s) => (
              <SelectItem key={s.value} value={s.value}>
                {t(s.key)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
    </div>
  );
}
