"use client";

import { ArrowLeft, Link2, Loader2, MessageCircle, Phone } from "lucide-react";
import Link from "next/link";
import { useState } from "react";
import { toast } from "sonner";

import { OrderStatusBadge } from "@/components/order/OrderStatusBadge";
import { CopyButton } from "@/components/shared/CopyButton";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { adminApi } from "@/lib/admin-api";
import { formatDateTime, METHOD_LABEL } from "@/lib/admin-format";
import { isApiError } from "@/lib/api-client";
import { formatPaisa } from "@/lib/money";
import { whatsappLink } from "@/lib/whatsapp";
import type { AdminOrder } from "@/types/admin";
import type { OrderStatus } from "@/types/api";

import { ConfirmationDialog } from "../ConfirmationDialog";
import { PaymentStatusBadge } from "../PaymentStatusBadge";

const ACTION_LABEL: Partial<Record<OrderStatus, string>> = {
  CONFIRMED: "Confirm order",
  PROCESSING: "Start processing",
  SHIPPED: "Mark as shipped",
  DELIVERED: "Mark as delivered",
  CANCELLED: "Cancel order",
};

export function OrderDetailView({ id }: { id: string }) {
  const q = useAdminQuery(`order-${id}`, () => adminApi.get<AdminOrder>(`/orders/${id}`));
  const [target, setTarget] = useState<OrderStatus | null>(null);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [link, setLink] = useState<string | null>(null);
  const [confirmLink, setConfirmLink] = useState(false);
  const o = q.data;

  if (q.error) return <p className="text-destructive">{q.error}</p>;
  if (!o) return <Loader2 className="mx-auto mt-20 size-6 animate-spin text-muted-foreground" aria-label="Loading" />;

  const changeStatus = async () => {
    if (!target) return;
    setBusy(true);
    setError(null);
    try {
      await adminApi.patch<AdminOrder>(`/orders/${o.id}/status`, { status: target, note: note.trim() || undefined });
      toast.success(`Order moved to ${target.replaceAll("_", " ").toLowerCase()}`);
      setTarget(null);
      setNote("");
      q.reload();
    } catch (e) {
      setError(isApiError(e) ? e.message : "Something went wrong.");
    } finally {
      setBusy(false);
    }
  };

  const waNumber = `88${o.customer_phone}`;
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-3">
        <Button asChild variant="ghost" size="sm">
          <Link href="/admin/orders">
            <ArrowLeft className="size-4" aria-hidden /> Orders
          </Link>
        </Button>
        <h1 className="font-mono text-2xl font-bold">{o.order_number}</h1>
        <OrderStatusBadge status={o.status} />
      </div>

      <div className="flex flex-wrap gap-2">
        {o.next_statuses.map((s) => (
          <Button key={s} variant={s === "CANCELLED" ? "destructive" : "default"} onClick={() => setTarget(s)}>
            {ACTION_LABEL[s] ?? s}
          </Button>
        ))}
        {o.status === "PAYMENT_SUBMITTED" && (
          <Button asChild variant="secondary">
            <Link href={`/admin/payments?id=${o.payments[0]?.id ?? ""}`}>Review payment</Link>
          </Button>
        )}
        <Button variant="outline" onClick={() => setConfirmLink(true)}>
          <Link2 className="size-4" aria-hidden /> New tracking link
        </Button>
      </div>
      {link && (
        <div className="flex flex-wrap items-center gap-2 rounded-lg border bg-emerald-50 p-3 text-sm">
          <code className="flex-1 truncate">{link}</code>
          <CopyButton value={link} label="tracking link" />
        </div>
      )}

      <div className="grid gap-6 lg:grid-cols-3">
        <section className="space-y-2 rounded-xl border bg-card p-4 lg:col-span-1">
          <h2 className="font-semibold">Customer</h2>
          <p className="font-medium">{o.customer_name}</p>
          <div className="flex flex-wrap gap-2">
            <Button asChild size="sm" variant="outline">
              <a href={`tel:${o.customer_phone}`}>
                <Phone className="size-4" aria-hidden /> {o.customer_phone}
              </a>
            </Button>
            <Button asChild size="sm" variant="outline">
              <a href={whatsappLink(waNumber, `Assalamu Alaikum ${o.customer_name}, about your order ${o.order_number}:`)} target="_blank" rel="noopener noreferrer">
                <MessageCircle className="size-4" aria-hidden /> WhatsApp
              </a>
            </Button>
          </div>
          <p className="text-sm whitespace-pre-line">{o.shipping_address}</p>
          <p className="text-sm text-muted-foreground">
            {o.area ? `${o.area}, ` : ""}
            {o.district}
          </p>
          {o.customer_note && <p className="rounded-md bg-muted p-2 text-sm">Note: {o.customer_note}</p>}
          <dl className="space-y-1 border-t pt-2 text-xs text-muted-foreground">
            <div>Placed: {formatDateTime(o.created_at)}</div>
            <div>Payment due: {formatDateTime(o.payment_due_at)}</div>
            {o.cancellation_reason && <div className="text-destructive">Cancelled: {o.cancellation_reason}</div>}
            {o.stock_released && <div>Stock has been returned to inventory.</div>}
          </dl>
        </section>

        <section className="space-y-3 rounded-xl border bg-card p-4 lg:col-span-2">
          <h2 className="font-semibold">Items</h2>
          <ul className="divide-y text-sm">
            {o.items.map((i) => (
              <li key={i.product_id} className="flex justify-between gap-3 py-2">
                <span>
                  {i.name} <span className="text-muted-foreground">× {i.quantity} @ {formatPaisa(i.unit_price_paisa)}</span>
                </span>
                <span className="tabular-nums">{formatPaisa(i.line_total_paisa)}</span>
              </li>
            ))}
          </ul>
          <dl className="space-y-1 border-t pt-2 text-sm">
            <div className="flex justify-between">
              <dt className="text-muted-foreground">Subtotal</dt>
              <dd className="tabular-nums">{formatPaisa(o.subtotal_paisa)}</dd>
            </div>
            <div className="flex justify-between">
              <dt className="text-muted-foreground">Delivery</dt>
              <dd className="tabular-nums">{formatPaisa(o.delivery_charge_paisa)}</dd>
            </div>
            <div className="flex justify-between text-base font-semibold">
              <dt>Total ({METHOD_LABEL[o.payment_method]})</dt>
              <dd className="tabular-nums">{formatPaisa(o.total_paisa)}</dd>
            </div>
          </dl>
        </section>
      </div>

      <div className="grid gap-6 lg:grid-cols-2">
        <section className="space-y-3 rounded-xl border bg-card p-4">
          <h2 className="font-semibold">Payments</h2>
          {o.payments.length === 0 && <p className="text-sm text-muted-foreground">No payment submitted yet.</p>}
          {o.payments.map((p) => (
            <Link key={p.id} href={`/admin/payments?id=${p.id}`} className="block rounded-lg border p-3 text-sm hover:bg-accent">
              <div className="flex items-center justify-between gap-2">
                <span className="font-mono font-semibold">{p.transaction_id}</span>
                <PaymentStatusBadge status={p.status} />
              </div>
              <p className="text-muted-foreground">
                {METHOD_LABEL[p.method]} from {p.sender_phone} ·{" "}
                <span className={p.amount_paisa === o.total_paisa ? "" : "font-semibold text-red-600"}>{formatPaisa(p.amount_paisa)}</span>
              </p>
              {p.rejection_reason && <p className="text-destructive">Reason: {p.rejection_reason}</p>}
              {p.reviewer_name && (
                <p className="text-xs text-muted-foreground">
                  Reviewed by {p.reviewer_name}, {formatDateTime(p.reviewed_at)}
                </p>
              )}
            </Link>
          ))}
        </section>
        <section className="space-y-3 rounded-xl border bg-card p-4">
          <h2 className="font-semibold">Timeline</h2>
          <ol className="space-y-3 text-sm">
            {o.timeline.map((e, i) => (
              <li key={i} className="border-l-2 pl-3">
                <div className="flex flex-wrap items-center gap-2">
                  <OrderStatusBadge status={e.to_status} />
                  <span className="text-xs text-muted-foreground">
                    {formatDateTime(e.created_at)} · {e.admin_name ?? e.actor_type.toLowerCase()}
                  </span>
                </div>
                {e.note && <p className="mt-1 text-muted-foreground">{e.note}</p>}
              </li>
            ))}
          </ol>
        </section>
      </div>

      <Dialog open={target !== null} onOpenChange={(open) => !open && setTarget(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{target ? ACTION_LABEL[target] : ""}</DialogTitle>
            <DialogDescription>
              {target === "CANCELLED"
                ? "The reserved stock goes back to inventory. If the customer already paid, refund them in bKash/Nagad and write it in the note."
                : "Add an optional note for the timeline (only admins see it)."}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-2">
            <Label htmlFor="status-note">{target === "CANCELLED" ? "Reason (required)" : "Note (optional)"}</Label>
            <Textarea id="status-note" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} rows={3} />
          </div>
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setTarget(null)} disabled={busy}>
              Back
            </Button>
            <Button
              variant={target === "CANCELLED" ? "destructive" : "default"}
              disabled={busy || (target === "CANCELLED" && note.trim().length === 0)}
              onClick={() => void changeStatus()}
            >
              {busy && <Loader2 className="size-4 animate-spin" aria-hidden />}
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmationDialog
        open={confirmLink}
        onOpenChange={setConfirmLink}
        title="Create a new tracking link?"
        description="The old link stops working immediately. Send the new link to the customer."
        confirmLabel="Create new link"
        onConfirm={async () => {
          const res = await adminApi.post<{ tracking_url: string }>(`/orders/${o.id}/tracking-link`);
          setLink(res.tracking_url);
          toast.success("New tracking link created");
        }}
      />
    </div>
  );
}
