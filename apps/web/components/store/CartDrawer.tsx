"use client";

import { ShoppingBag, ShoppingCart, Trash2 } from "lucide-react";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { useHydrated } from "@/hooks/use-hydrated";
import { formatPaisa } from "@/lib/money";
import { cartCount, cartSubtotal, useCartStore } from "@/stores/cart";

import { ProductImage } from "./ProductImage";
import { QuantitySelector } from "./QuantitySelector";

/** Cart icon with count; opens a side drawer with the cart lines. */
export function CartDrawer() {
  const t = useTranslations("cart");
  const th = useTranslations("header");
  const tp = useTranslations("product");
  const hydrated = useHydrated();
  const items = useCartStore((s) => s.items);
  const setQuantity = useCartStore((s) => s.setQuantity);
  const remove = useCartStore((s) => s.remove);
  const [open, setOpen] = useState(false);
  const count = hydrated ? cartCount(items) : 0;

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button variant="ghost" size="icon" className="relative" aria-label={th("cartWithCount", { count })}>
          <ShoppingCart className="size-5" />
          {count > 0 && (
            <span className="absolute -top-0.5 -right-0.5 flex min-w-5 items-center justify-center rounded-full bg-primary px-1 text-[11px] font-semibold text-primary-foreground tabular-nums">
              {count > 99 ? "99+" : count}
            </span>
          )}
        </Button>
      </SheetTrigger>
      <SheetContent className="flex w-full flex-col gap-0 sm:max-w-md">
        <SheetHeader className="border-b">
          <SheetTitle>{t("drawerTitle")}</SheetTitle>
          <SheetDescription>{t("items", { count })}</SheetDescription>
        </SheetHeader>
        {hydrated && items.length === 0 ? (
          <div className="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center">
            <ShoppingBag className="size-10 text-muted-foreground" aria-hidden />
            <p className="font-medium">{t("empty")}</p>
            <Button asChild variant="outline" onClick={() => setOpen(false)}>
              <Link href="/products">{t("continueShopping")}</Link>
            </Button>
          </div>
        ) : (
          <ul className="flex-1 divide-y overflow-y-auto px-4">
            {items.map((item) => (
              <li key={item.product_id} className="flex gap-3 py-4">
                <ProductImage src={item.image_url} alt={item.name} sizes="64px" noImageLabel={tp("noImage")} className="size-16 shrink-0" />
                <div className="flex min-w-0 flex-1 flex-col gap-2">
                  <Link href={`/products/${item.slug}`} className="line-clamp-2 text-sm font-medium hover:underline" onClick={() => setOpen(false)}>
                    {item.name}
                  </Link>
                  <div className="flex items-center justify-between gap-2">
                    <QuantitySelector size="sm" value={item.quantity} onChange={(q) => setQuantity(item.product_id, q)} />
                    <span className="text-sm font-semibold tabular-nums">{formatPaisa(item.unit_price_paisa * item.quantity)}</span>
                  </div>
                </div>
                <Button variant="ghost" size="icon" className="size-8 shrink-0" aria-label={t("removeItem", { name: item.name })} onClick={() => remove(item.product_id)}>
                  <Trash2 className="size-4" />
                </Button>
              </li>
            ))}
          </ul>
        )}
        {hydrated && items.length > 0 && (
          <SheetFooter className="border-t">
            <div className="flex items-center justify-between text-sm">
              <span className="text-muted-foreground">{t("estimatedSubtotal")}</span>
              <span className="text-base font-semibold tabular-nums">{formatPaisa(cartSubtotal(items))}</span>
            </div>
            <Button asChild size="lg" onClick={() => setOpen(false)}>
              <Link href="/cart">{tp("viewCart")}</Link>
            </Button>
          </SheetFooter>
        )}
      </SheetContent>
    </Sheet>
  );
}
