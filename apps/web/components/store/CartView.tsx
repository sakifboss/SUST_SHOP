"use client";

import { AlertTriangle, Loader2, ShoppingBag, Trash2 } from "lucide-react";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { useEffect, useMemo, useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useHydrated } from "@/hooks/use-hydrated";
import { apiData } from "@/lib/api-client";
import { DISTRICTS, isDistrict } from "@/lib/districts";
import { formatPaisa } from "@/lib/money";
import { cartCount, type CartItem, useCartStore } from "@/stores/cart";
import type { Quote, QuoteItem } from "@/types/api";

import { CartSummary } from "./CartSummary";
import { EmptyState } from "./EmptyState";
import { ProductImage } from "./ProductImage";
import { QuantitySelector } from "./QuantitySelector";

export function fetchQuote(items: CartItem[], district: string | null, signal?: AbortSignal): Promise<Quote> {
  return apiData<Quote>("/api/v1/checkout/quote", {
    method: "POST",
    json: { items: items.map((i) => ({ product_id: i.product_id, quantity: i.quantity })), district },
    signal,
  });
}

type QuoteState = { status: "loading" } | { status: "error" } | { status: "ready"; quote: Quote };

/** A cart line where the server price differs from the snapshot the customer saw. */
function priceChanged(item: CartItem, q: QuoteItem | undefined): boolean {
  return !!q && q.problem === null && q.unit_price_paisa !== null && q.unit_price_paisa !== item.unit_price_paisa;
}

export function CartView() {
  const t = useTranslations("cart");
  const tp = useTranslations("product");
  const hydrated = useHydrated();
  const items = useCartStore((s) => s.items);
  const district = useCartStore((s) => s.district);
  const { setQuantity, remove, syncProduct, setDistrict } = useCartStore.getState();
  const [state, setState] = useState<QuoteState>({ status: "loading" });

  // Re-quote whenever lines or the district change (short debounce while clicking +/-).
  const key = JSON.stringify([items.map((i) => [i.product_id, i.quantity]), district]);
  useEffect(() => {
    if (!hydrated || items.length === 0) return;
    const ctrl = new AbortController();
    const timer = setTimeout(() => {
      setState((s) => (s.status === "ready" ? s : { status: "loading" }));
      fetchQuote(items, district, ctrl.signal)
        .then((quote) => setState({ status: "ready", quote }))
        .catch(() => {
          if (!ctrl.signal.aborted) setState({ status: "error" });
        });
    }, 250);
    return () => {
      clearTimeout(timer);
      ctrl.abort();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- `key` captures items + district
  }, [key, hydrated]);

  const quoteByID = useMemo(() => {
    const m = new Map<number, QuoteItem>();
    if (state.status === "ready") for (const q of state.quote.items) m.set(q.product_id, q);
    return m;
  }, [state]);

  if (!hydrated) {
    return (
      <div className="flex items-center justify-center py-20 text-muted-foreground">
        <Loader2 className="size-6 animate-spin" aria-label={t("checking")} />
      </div>
    );
  }
  if (items.length === 0) {
    return (
      <EmptyState icon={ShoppingBag} title={t("empty")} body={t("emptyHint")}>
        <Button asChild>
          <Link href="/products">{t("continueShopping")}</Link>
        </Button>
      </EmptyState>
    );
  }

  const quote = state.status === "ready" ? state.quote : null;
  const anyPriceChanged = items.some((i) => priceChanged(i, quoteByID.get(i.product_id)));
  const blocked = !quote || quote.has_problems || anyPriceChanged || !quote.store_open;

  return (
    <div className="grid gap-6 lg:grid-cols-[1fr_22rem] lg:items-start">
      <ul className="divide-y rounded-xl border bg-card">
        {items.map((item) => {
          const q = quoteByID.get(item.product_id);
          const unit = q?.unit_price_paisa ?? item.unit_price_paisa;
          const changed = priceChanged(item, q);
          return (
            <li key={item.product_id} className="flex gap-3 p-4" data-testid={`cart-line-${item.product_id}`}>
              <ProductImage src={item.image_url} alt={item.name} sizes="96px" noImageLabel={tp("noImage")} className="size-20 shrink-0 sm:size-24" />
              <div className="flex min-w-0 flex-1 flex-col gap-2">
                <div className="flex items-start justify-between gap-2">
                  <Link href={`/products/${item.slug}`} className="line-clamp-2 font-medium hover:underline">
                    {item.name}
                  </Link>
                  <Button variant="ghost" size="icon" className="size-8 shrink-0" aria-label={t("removeItem", { name: item.name })} onClick={() => remove(item.product_id)}>
                    <Trash2 className="size-4" />
                  </Button>
                </div>
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <QuantitySelector size="sm" value={item.quantity} onChange={(n) => setQuantity(item.product_id, n)} />
                  <div className="text-right text-sm">
                    <p className="text-muted-foreground tabular-nums">{t("lineTotal", { qty: item.quantity, price: formatPaisa(unit) })}</p>
                    <p className="font-semibold tabular-nums">{formatPaisa(unit * item.quantity)}</p>
                  </div>
                </div>
                {q?.problem && (
                  <Alert variant="destructive" className="py-2">
                    <AlertTriangle className="size-4" />
                    <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
                      <span>
                        {q.problem === "UNAVAILABLE" && t("problemUnavailable")}
                        {q.problem === "OUT_OF_STOCK" && t("problemOutOfStock")}
                        {q.problem === "INSUFFICIENT_STOCK" && t("problemInsufficient", { count: q.available_quantity ?? 0 })}
                      </span>
                      {q.problem === "INSUFFICIENT_STOCK" && (q.available_quantity ?? 0) > 0 ? (
                        <Button size="sm" variant="outline" onClick={() => setQuantity(item.product_id, q.available_quantity ?? 1)}>
                          {t("setQuantity", { count: q.available_quantity ?? 0 })}
                        </Button>
                      ) : (
                        <Button size="sm" variant="outline" onClick={() => remove(item.product_id)}>
                          {t("remove")}
                        </Button>
                      )}
                    </AlertDescription>
                  </Alert>
                )}
                {changed && q && (
                  <Alert className="border-amber-300 bg-amber-50 py-2 text-amber-950">
                    <AlertTriangle className="size-4" />
                    <AlertDescription className="flex flex-wrap items-center justify-between gap-2 text-amber-950">
                      <span>{t("priceChanged", { old: formatPaisa(item.unit_price_paisa), new: formatPaisa(q.unit_price_paisa ?? 0) })}</span>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() =>
                          syncProduct(item.product_id, {
                            unit_price_paisa: q.unit_price_paisa ?? item.unit_price_paisa,
                            name: q.name ?? item.name,
                            slug: q.slug ?? item.slug,
                            image_url: q.image_url,
                          })
                        }
                      >
                        {t("acceptPrice")}
                      </Button>
                    </AlertDescription>
                  </Alert>
                )}
              </div>
            </li>
          );
        })}
      </ul>

      <div className="space-y-4 lg:sticky lg:top-32">
        <div className="space-y-2 rounded-xl border bg-card p-4">
          <Label htmlFor="cart-district">{t("district")}</Label>
          <Select value={district ?? ""} onValueChange={(v) => setDistrict(isDistrict(v) ? v : null)}>
            <SelectTrigger id="cart-district" className="w-full">
              <SelectValue placeholder={t("chooseDistrict")} />
            </SelectTrigger>
            <SelectContent className="max-h-72">
              {DISTRICTS.map((d) => (
                <SelectItem key={d} value={d}>
                  {d}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {!district && <p className="text-xs text-muted-foreground">{t("chooseDistrictHint")}</p>}
        </div>

        <CartSummary
          itemCount={cartCount(items)}
          subtotalPaisa={quote?.subtotal_paisa ?? 0}
          deliveryChargePaisa={quote?.delivery_charge_paisa ?? null}
          totalPaisa={quote?.total_paisa ?? null}
        >
          {state.status === "loading" && (
            <p className="flex items-center gap-2 text-sm text-muted-foreground" role="status">
              <Loader2 className="size-4 animate-spin" aria-hidden /> {t("checking")}
            </p>
          )}
          {state.status === "error" && (
            <p className="text-sm text-destructive" role="alert">
              {t("quoteError")}
            </p>
          )}
          {quote && !quote.store_open && (
            <p className="text-sm text-destructive" role="alert">
              {t("storeClosed")}
            </p>
          )}
          {quote && (quote.has_problems || anyPriceChanged) && (
            <p className="text-sm text-destructive" role="alert">
              {t("fixProblems")}
            </p>
          )}
          {blocked ? (
            <Button size="lg" className="w-full" disabled>
              {t("checkout")}
            </Button>
          ) : (
            <Button asChild size="lg" className="w-full">
              <Link href="/checkout">{t("checkout")}</Link>
            </Button>
          )}
          <p className="text-xs text-muted-foreground">{t("pricesNote")}</p>
        </CartSummary>
      </div>
    </div>
  );
}
