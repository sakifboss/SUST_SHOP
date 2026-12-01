"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { AlertTriangle, Loader2, ShoppingBag } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { useEffect, useMemo, useState } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";

import { CartSummary } from "@/components/store/CartSummary";
import { fetchQuote } from "@/components/store/CartView";
import { EmptyState } from "@/components/store/EmptyState";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel, FieldSet, FieldLegend } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { useHydrated } from "@/hooks/use-hydrated";
import { apiData, isApiError } from "@/lib/api-client";
import { DISTRICTS, isDistrict } from "@/lib/districts";
import { formatPaisa } from "@/lib/money";
import { getRecentOrders, saveOrder } from "@/lib/order-storage";
import { uuidv4 } from "@/lib/uuid";
import { type CheckoutInput, checkoutSchema, type CheckoutValues } from "@/schemas/checkout";
import { cartCount, type CartItem, useCartStore } from "@/stores/cart";
import type { OrderCreated, PaymentAccount, Quote } from "@/types/api";

import { PaymentSelector } from "./PaymentSelector";

export function createOrder(values: CheckoutValues, items: CartItem[], idempotencyKey: string): Promise<OrderCreated> {
  return apiData<OrderCreated>("/api/v1/orders", {
    method: "POST",
    headers: { "Idempotency-Key": idempotencyKey },
    json: {
      items: items.map((i) => ({ product_id: i.product_id, quantity: i.quantity })),
      customer_name: values.customer_name,
      customer_phone: values.customer_phone,
      shipping_address: values.shipping_address,
      district: values.district,
      area: values.area || undefined,
      customer_note: values.customer_note || undefined,
      payment_method: values.payment_method,
    },
  });
}

const FORM_FIELDS = ["customer_name", "customer_phone", "shipping_address", "district", "area", "customer_note", "payment_method"] as const;

export function CheckoutForm({ methods, storeOpen }: { methods: PaymentAccount[]; storeOpen: boolean }) {
  const t = useTranslations("checkout");
  const tv = useTranslations("validation");
  const tc = useTranslations("cart");
  const router = useRouter();
  const hydrated = useHydrated();
  const items = useCartStore((s) => s.items);
  const savedDistrict = useCartStore((s) => s.district);
  // One key per checkout attempt: retries after a network error can never create a second order.
  const [idempotencyKey, setIdempotencyKey] = useState(uuidv4);
  const [serverError, setServerError] = useState<string | null>(null);
  const [quote, setQuote] = useState<Quote | null>(null);

  const form = useForm<CheckoutInput, unknown, CheckoutValues>({
    resolver: zodResolver(checkoutSchema),
    mode: "onTouched",
    defaultValues: {
      customer_name: "",
      customer_phone: "",
      shipping_address: "",
      district: undefined,
      area: "",
      customer_note: "",
      payment_method: methods.length === 1 ? methods[0]?.method : undefined,
    },
  });
  const { register, handleSubmit, formState, setError, control, setValue, getValues } = form;
  const district = useWatch({ control, name: "district" });

  useEffect(() => {
    if (hydrated && savedDistrict && !getValues("district")) setValue("district", savedDistrict);
  }, [hydrated, savedDistrict, setValue, getValues]);

  // Summary always comes from the server quote (current prices + delivery for the district).
  const quoteKey = JSON.stringify([items.map((i) => [i.product_id, i.quantity]), district ?? null]);
  useEffect(() => {
    if (!hydrated || items.length === 0) return;
    const ctrl = new AbortController();
    fetchQuote(items, isDistrict(district) ? district : null, ctrl.signal)
      .then(setQuote)
      .catch(() => {
        if (!ctrl.signal.aborted) setQuote(null);
      });
    return () => ctrl.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- quoteKey captures items + district
  }, [quoteKey, hydrated]);

  const cartChanged = useMemo(() => {
    if (!quote) return false;
    if (quote.has_problems) return true;
    return items.some((i) => {
      const q = quote.items.find((x) => x.product_id === i.product_id);
      return q?.unit_price_paisa != null && q.unit_price_paisa !== i.unit_price_paisa;
    });
  }, [quote, items]);

  const err = (code?: string) => (code ? (tv.has(code) ? tv(code) : tv("invalid")) : undefined);

  const onSubmit = async (values: CheckoutValues) => {
    setServerError(null);
    try {
      const order = await createOrder(values, items, idempotencyKey);
      saveOrder({ ...order, customer_name: values.customer_name, created_at: new Date().toISOString() });
      useCartStore.getState().clear(); // only after the order exists
      router.push("/order/success");
    } catch (e) {
      if (!isApiError(e)) return setServerError(t("genericError"));
      switch (e.code) {
        case "INSUFFICIENT_STOCK":
        case "PRODUCT_UNAVAILABLE":
          return router.push("/cart?changed=1");
        case "ORDER_ALREADY_PLACED": {
          const num = typeof e.body.order_number === "string" ? e.body.order_number : "";
          if (getRecentOrders().some((r) => r.order_number === num)) {
            useCartStore.getState().clear();
            return router.push("/order/success");
          }
          return setServerError(t("alreadyPlaced", { number: num }));
        }
        case "STORE_CLOSED":
          return setServerError(t("storeClosed"));
        case "NETWORK_ERROR":
          return setServerError(t("networkError")); // keep the same key for a safe retry
      }
      let mapped = false;
      for (const [field, code] of Object.entries(e.fields)) {
        if ((FORM_FIELDS as readonly string[]).includes(field)) {
          setError(field as (typeof FORM_FIELDS)[number], { message: code });
          mapped = true;
        }
      }
      // Validation errors wrote nothing: a fresh key is fine for the corrected attempt.
      if (e.status === 422) setIdempotencyKey(uuidv4());
      if (!mapped) setServerError(t("genericError"));
    }
  };

  if (!hydrated) {
    return (
      <div className="flex justify-center py-20 text-muted-foreground">
        <Loader2 className="size-6 animate-spin" aria-label={tc("checking")} />
      </div>
    );
  }
  if (items.length === 0) {
    return (
      <EmptyState icon={ShoppingBag} title={t("emptyCart")} body={tc("emptyHint")}>
        <Button asChild>
          <Link href="/products">{tc("continueShopping")}</Link>
        </Button>
      </EmptyState>
    );
  }

  const disabled = formState.isSubmitting || !storeOpen || methods.length === 0 || cartChanged;

  return (
    <form onSubmit={handleSubmit(onSubmit)} noValidate className="grid gap-6 lg:grid-cols-[1fr_24rem] lg:items-start">
      <div className="space-y-6">
        <FieldSet className="rounded-xl border bg-card p-4 sm:p-5">
          <FieldLegend>{t("contact")}</FieldLegend>
          <FieldGroup>
            <Field data-invalid={!!formState.errors.customer_name}>
              <FieldLabel htmlFor="customer_name">{t("name")}</FieldLabel>
              <Input id="customer_name" autoComplete="name" aria-invalid={!!formState.errors.customer_name} {...register("customer_name")} />
              <FieldError>{err(formState.errors.customer_name?.message)}</FieldError>
            </Field>
            <Field data-invalid={!!formState.errors.customer_phone}>
              <FieldLabel htmlFor="customer_phone">{t("phone")}</FieldLabel>
              <Input id="customer_phone" type="tel" inputMode="tel" autoComplete="tel" placeholder="01XXXXXXXXX"
                aria-invalid={!!formState.errors.customer_phone} {...register("customer_phone")} />
              <FieldDescription>{t("phoneHint")}</FieldDescription>
              <FieldError>{err(formState.errors.customer_phone?.message)}</FieldError>
            </Field>
            <Field data-invalid={!!formState.errors.shipping_address}>
              <FieldLabel htmlFor="shipping_address">{t("address")}</FieldLabel>
              <Textarea id="shipping_address" rows={3} autoComplete="street-address" aria-invalid={!!formState.errors.shipping_address}
                {...register("shipping_address")} />
              <FieldDescription>{t("addressHint")}</FieldDescription>
              <FieldError>{err(formState.errors.shipping_address?.message)}</FieldError>
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Controller
                control={control}
                name="district"
                render={({ field, fieldState }) => (
                  <Field data-invalid={!!fieldState.error}>
                    <FieldLabel htmlFor="district">{t("district")}</FieldLabel>
                    <Select
                      value={field.value ?? ""}
                      onValueChange={(v) => {
                        field.onChange(v);
                        if (isDistrict(v)) useCartStore.getState().setDistrict(v);
                      }}
                    >
                      <SelectTrigger id="district" className="w-full" aria-invalid={!!fieldState.error} onBlur={field.onBlur}>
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
                    <FieldError>{err(fieldState.error?.message)}</FieldError>
                  </Field>
                )}
              />
              <Field data-invalid={!!formState.errors.area}>
                <FieldLabel htmlFor="area">{t("area")}</FieldLabel>
                <Input id="area" autoComplete="address-level3" {...register("area")} />
                <FieldError>{err(formState.errors.area?.message)}</FieldError>
              </Field>
            </div>
            <Field data-invalid={!!formState.errors.customer_note}>
              <FieldLabel htmlFor="customer_note">{t("note")}</FieldLabel>
              <Textarea id="customer_note" rows={2} {...register("customer_note")} />
              <FieldError>{err(formState.errors.customer_note?.message)}</FieldError>
            </Field>
          </FieldGroup>
        </FieldSet>

        <FieldSet className="rounded-xl border bg-card p-4 sm:p-5">
          <FieldLegend>{t("payment")}</FieldLegend>
          <FieldDescription>{t("paymentHint")}</FieldDescription>
          {methods.length === 0 ? (
            <Alert variant="destructive">
              <AlertDescription>{t("noMethods")}</AlertDescription>
            </Alert>
          ) : (
            <Controller
              control={control}
              name="payment_method"
              render={({ field, fieldState }) => (
                <Field data-invalid={!!fieldState.error}>
                  <PaymentSelector methods={methods} value={field.value} onChange={field.onChange} invalid={!!fieldState.error} />
                  <FieldError>{err(fieldState.error?.message)}</FieldError>
                </Field>
              )}
            />
          )}
        </FieldSet>
      </div>

      <div className="space-y-4 lg:sticky lg:top-32">
        <section className="space-y-3 rounded-xl border bg-card p-4">
          <div className="flex items-center justify-between">
            <h2 className="font-semibold">{t("summary")}</h2>
            <Link href="/cart" className="text-sm text-primary hover:underline">
              {t("editCart")}
            </Link>
          </div>
          <ul className="divide-y text-sm">
            {items.map((i) => {
              const q = quote?.items.find((x) => x.product_id === i.product_id);
              const unit = q?.unit_price_paisa ?? i.unit_price_paisa;
              return (
                <li key={i.product_id} className="flex justify-between gap-3 py-2">
                  <span className="min-w-0">
                    <span className="line-clamp-2">{i.name}</span>
                    <span className="text-xs text-muted-foreground tabular-nums">{tc("lineTotal", { qty: i.quantity, price: formatPaisa(unit) })}</span>
                  </span>
                  <span className="shrink-0 font-medium tabular-nums">{formatPaisa(unit * i.quantity)}</span>
                </li>
              );
            })}
          </ul>
        </section>
        <CartSummary
          itemCount={cartCount(items)}
          subtotalPaisa={quote?.subtotal_paisa ?? 0}
          deliveryChargePaisa={quote?.delivery_charge_paisa ?? null}
          totalPaisa={quote?.total_paisa ?? null}
        >
          {cartChanged && (
            <Alert variant="destructive">
              <AlertTriangle className="size-4" />
              <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
                <span>{t("cartChanged")}</span>
                <Button asChild size="sm" variant="outline">
                  <Link href="/cart">{t("reviewCart")}</Link>
                </Button>
              </AlertDescription>
            </Alert>
          )}
          {!storeOpen && (
            <p className="text-sm text-destructive" role="alert">
              {t("storeClosed")}
            </p>
          )}
          {serverError && (
            <Alert variant="destructive" role="alert">
              <AlertDescription>{serverError}</AlertDescription>
            </Alert>
          )}
          <Button type="submit" size="lg" className="w-full" disabled={disabled}>
            {formState.isSubmitting && <Loader2 className="size-4 animate-spin" aria-hidden />}
            {formState.isSubmitting ? t("placing") : t("placeOrder")}
          </Button>
          <p className="text-xs text-muted-foreground">{tc("pricesNote")}</p>
        </CartSummary>
      </div>
    </form>
  );
}
