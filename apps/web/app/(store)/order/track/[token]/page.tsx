import { AlertTriangle, Phone, Truck } from "lucide-react";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getFormatter, getTranslations } from "next-intl/server";

import { OrderStatusBadge } from "@/components/order/OrderStatusBadge";
import { OrderTimeline } from "@/components/order/OrderTimeline";
import { PaymentInstructions } from "@/components/order/PaymentInstructions";
import { TrackPayment } from "@/components/order/TrackPayment";
import { WhatsAppOrderButton } from "@/components/order/WhatsAppOrderButton";
import { ProductImage } from "@/components/store/ProductImage";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { apiData, isApiError } from "@/lib/api-client";
import { formatPaisa } from "@/lib/money";
import { getStore } from "@/services/catalog";
import type { Tracking } from "@/types/api";

type Props = { params: Promise<{ token: string }> };

// The URL holds a secret token: never index, never leak it via Referer (headers set in next.config.ts).
export const metadata: Metadata = { robots: { index: false, follow: false }, referrer: "no-referrer" };

async function getTracking(token: string): Promise<Tracking | null> {
  if (!/^[A-Za-z0-9_-]{43}$/.test(token)) return null;
  try {
    return await apiData<Tracking>(`/api/v1/orders/track/${token}`, { cache: "no-store" });
  } catch (e) {
    if (isApiError(e) && e.status === 404) return null;
    throw e;
  }
}

export default async function TrackOrderPage({ params }: Props) {
  const { token } = await params;
  const [order, store] = await Promise.all([getTracking(token), getStore()]);
  if (!order) notFound();

  const t = await getTranslations("order");
  const tm = await getTranslations("methods");
  const tps = await getTranslations("paymentStatus");
  const format = await getFormatter();

  return (
    <div className="mx-auto max-w-3xl space-y-6 px-4 py-8">
      <header className="space-y-2">
        <div className="flex flex-wrap items-center gap-3">
          <h1 className="font-mono text-xl font-bold whitespace-nowrap sm:text-2xl">{t("trackTitle", { number: order.order_number })}</h1>
          <OrderStatusBadge status={order.status} />
        </div>
        <p className="text-sm text-muted-foreground">
          {t("placedOn", { date: format.dateTime(new Date(order.created_at), { dateStyle: "medium", timeStyle: "short" }) })}
        </p>
        <p className="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
          <span className="inline-flex items-center gap-1">
            <Truck className="size-4" aria-hidden /> {t("deliveryTo", { district: order.district })}
          </span>
          <span className="inline-flex items-center gap-1">
            <Phone className="size-4" aria-hidden /> {t("phone", { phone: order.customer_phone_masked })}
          </span>
        </p>
      </header>

      {order.status === "PAYMENT_REJECTED" && (
        <Alert variant="destructive">
          <AlertTriangle className="size-4" />
          <AlertTitle>{tps("REJECTED")}</AlertTitle>
          <AlertDescription>
            {order.payment?.rejection_reason && <p>{t("rejectedReason", { reason: order.payment.rejection_reason })}</p>}
            <p>{t("rejectedHelp")}</p>
          </AlertDescription>
        </Alert>
      )}
      {order.status === "CANCELLED" && (
        <Alert>
          <AlertTriangle className="size-4" />
          <AlertDescription>{t("cancelledHelp")}</AlertDescription>
        </Alert>
      )}

      {order.status === "PENDING_PAYMENT" && order.payment_account && (
        <>
          <PaymentInstructions account={order.payment_account} totalPaisa={order.total_paisa} dueAt={order.payment_due_at} />
          <TrackPayment token={token} method={order.payment_method} totalPaisa={order.total_paisa} />
        </>
      )}

      {order.payment && (
        <section className="space-y-1 rounded-xl border bg-card p-4 text-sm sm:p-5">
          <h2 className="mb-2 font-semibold">{t("paymentTitle")}</h2>
          <p className="font-medium">{tps(order.payment.status)}</p>
          <p className="text-muted-foreground">{t("paymentMethod", { method: tm(order.payment_method) })}</p>
          <p className="font-mono text-muted-foreground">{t("paymentTrx", { trx: order.payment.transaction_id })}</p>
          <p className="text-muted-foreground">{t("paymentAmount", { amount: formatPaisa(order.payment.amount_paisa) })}</p>
        </section>
      )}

      <section className="rounded-xl border bg-card p-4 sm:p-5">
        <h2 className="mb-4 font-semibold">{t("timeline")}</h2>
        <OrderTimeline events={order.timeline} />
      </section>

      <section className="space-y-3 rounded-xl border bg-card p-4 sm:p-5">
        <h2 className="font-semibold">{t("items")}</h2>
        <ul className="divide-y">
          {order.items.map((i) => (
            <li key={i.product_id} className="flex items-center gap-3 py-3">
              <ProductImage src={i.image_url} alt={i.name} sizes="56px" noImageLabel="" className="size-14 shrink-0" />
              <div className="min-w-0 flex-1 text-sm">
                <p className="line-clamp-2 font-medium">{i.name}</p>
                <p className="text-muted-foreground tabular-nums">
                  {t("qty", { qty: i.quantity })} × {formatPaisa(i.unit_price_paisa)}
                </p>
              </div>
              <span className="text-sm font-semibold tabular-nums">{formatPaisa(i.line_total_paisa)}</span>
            </li>
          ))}
        </ul>
        <dl className="space-y-1 border-t pt-3 text-sm">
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
            <dd className="tabular-nums" data-testid="track-total">
              {formatPaisa(order.total_paisa)}
            </dd>
          </div>
        </dl>
      </section>

      <WhatsAppOrderButton
        number={store.whatsapp_number}
        token={token}
        order={{
          orderNumber: order.order_number,
          totalPaisa: order.total_paisa,
          method: order.payment_method,
          transactionId: order.payment?.transaction_id,
          items: order.items.map((i) => ({ name: i.name, quantity: i.quantity })),
        }}
      />
    </div>
  );
}
