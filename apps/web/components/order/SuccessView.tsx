"use client";

import { CheckCircle2, ExternalLink, PackageSearch } from "lucide-react";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { useState, useSyncExternalStore } from "react";

import { CopyButton } from "@/components/shared/CopyButton";
import { EmptyState } from "@/components/store/EmptyState";
import { Button } from "@/components/ui/button";
import { formatPaisa } from "@/lib/money";
import { getLastOrder, type LastOrder, trackingPath } from "@/lib/order-storage";

import { PaymentForm } from "./PaymentForm";
import { PaymentInstructions } from "./PaymentInstructions";
import { WhatsAppOrderButton } from "./WhatsAppOrderButton";

const noop = () => () => {};
let cached: { raw: string | null; order: LastOrder | null } = { raw: null, order: null };

/** Reads the last order from localStorage (stable snapshot for useSyncExternalStore). */
function readLastOrder(): LastOrder | null {
  const raw = window.localStorage.getItem("bdshop-last-order");
  if (raw !== cached.raw) cached = { raw, order: getLastOrder() };
  return cached.order;
}

export function SuccessView({ whatsappNumber }: { whatsappNumber: string | null }) {
  const t = useTranslations("order");
  const tc = useTranslations("cart");
  const order = useSyncExternalStore(noop, readLastOrder, () => undefined);
  const [trxId, setTrxId] = useState<string | null>(null);

  if (order === undefined) return null; // server render / before hydration
  if (!order) {
    return (
      <EmptyState icon={PackageSearch} title={t("notFoundTitle")} body={t("notFoundBody")}>
        <Button asChild>
          <Link href="/products">{tc("continueShopping")}</Link>
        </Button>
      </EmptyState>
    );
  }

  const path = trackingPath(order.tracking_token);
  const fullUrl = `${window.location.origin}${path}`;
  const messageOrder = {
    orderNumber: order.order_number,
    name: order.customer_name,
    totalPaisa: order.total_paisa,
    method: order.payment_method,
    transactionId: trxId,
    items: order.items.map((i) => ({ name: i.name, quantity: i.quantity })),
  };

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <section className="space-y-2 text-center">
        <CheckCircle2 className="mx-auto size-12 text-emerald-600" aria-hidden />
        <h1 className="text-2xl font-bold tracking-tight">{t("successTitle")}</h1>
        <p className="text-muted-foreground">{t("successBody")}</p>
        <div className="inline-flex flex-wrap items-center justify-center gap-x-3 gap-y-1 rounded-lg border bg-card px-3 py-2">
          <span className="text-sm text-muted-foreground">{t("orderNumber")}</span>
          <span className="font-mono text-lg font-bold whitespace-nowrap" data-testid="order-number">
            {order.order_number}
          </span>
          <CopyButton value={order.order_number} label={t("orderNumber")} />
        </div>
      </section>

      {trxId === null && <PaymentInstructions account={order.payment_account} totalPaisa={order.total_paisa} dueAt={order.payment_due_at} />}

      <PaymentForm
        token={order.tracking_token}
        method={order.payment_method}
        totalPaisa={order.total_paisa}
        onSubmitted={(res) => setTrxId(res.transaction_id)}
      />

      <section className="space-y-3 rounded-xl border bg-card p-4 sm:p-5">
        <h2 className="font-semibold">{t("trackingLink")}</h2>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <code className="flex-1 truncate rounded-md bg-muted px-3 py-2 text-xs" data-testid="tracking-url">
            {fullUrl}
          </code>
          <div className="flex gap-2">
            <CopyButton value={fullUrl} label={t("trackingLink")} />
            <Button asChild size="sm">
              <Link href={path}>
                <ExternalLink className="size-4" aria-hidden /> {t("openTracking")}
              </Link>
            </Button>
          </div>
        </div>
        <p className="text-xs text-muted-foreground">{t("trackingHint")}</p>
        <WhatsAppOrderButton number={whatsappNumber} token={order.tracking_token} order={messageOrder} />
      </section>

      <section className="space-y-2 rounded-xl border bg-card p-4 sm:p-5">
        <h2 className="font-semibold">{t("items")}</h2>
        <ul className="divide-y text-sm">
          {order.items.map((i) => (
            <li key={i.product_id} className="flex justify-between gap-3 py-2">
              <span>
                {i.name} <span className="text-muted-foreground">× {i.quantity}</span>
              </span>
              <span className="tabular-nums">{formatPaisa(i.line_total_paisa)}</span>
            </li>
          ))}
        </ul>
        <dl className="space-y-1 border-t pt-2 text-sm">
          <div className="flex justify-between">
            <dt className="text-muted-foreground">{t("subtotal")}</dt>
            <dd className="tabular-nums">{formatPaisa(order.subtotal_paisa)}</dd>
          </div>
          <div className="flex justify-between">
            <dt className="text-muted-foreground">{t("delivery")}</dt>
            <dd className="tabular-nums">{formatPaisa(order.delivery_charge_paisa)}</dd>
          </div>
          <div className="flex justify-between text-base font-semibold">
            <dt>{t("total")}</dt>
            <dd className="tabular-nums">{formatPaisa(order.total_paisa)}</dd>
          </div>
        </dl>
      </section>
    </div>
  );
}
