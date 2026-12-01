"use client";

import { AlertTriangle, ExternalLink, Loader2, ShieldCheck } from "lucide-react";
import Link from "next/link";
import { useState } from "react";

import { OrderStatusBadge } from "@/components/order/OrderStatusBadge";
import { CopyButton } from "@/components/shared/CopyButton";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { adminApi } from "@/lib/admin-api";
import { formatDateTime, METHOD_LABEL } from "@/lib/admin-format";
import { isApiError } from "@/lib/api-client";
import { formatPaisa } from "@/lib/money";
import type { AdminPayment } from "@/types/admin";

import { PaymentStatusBadge } from "./PaymentStatusBadge";

type Action = "verify" | "confirm" | "reject";

/** Side panel to verify or reject one payment. Verification is always a manual human decision. */
export function PaymentReviewPanel({ payment, onDone }: { payment: AdminPayment; onDone: (p: AdminPayment) => void }) {
  const [note, setNote] = useState("");
  const [reason, setReason] = useState("");
  const [acknowledged, setAcknowledged] = useState(false);
  const [rejecting, setRejecting] = useState(false);
  const [busy, setBusy] = useState<Action | null>(null);
  const [error, setError] = useState<string | null>(null);
  const method = METHOD_LABEL[payment.method];
  const pending = payment.status === "PENDING_VERIFICATION";
  const mismatch = !payment.amount_matches;
  const diff = payment.amount_paisa - payment.order_total_paisa;

  const run = async (action: Action) => {
    setBusy(action);
    setError(null);
    try {
      const res =
        action === "reject"
          ? await adminApi.post<AdminPayment>(`/payments/${payment.id}/reject`, { reason: reason.trim(), note: note.trim() || undefined })
          : await adminApi.post<AdminPayment>(`/payments/${payment.id}/verify`, {
              note: note.trim() || undefined,
              confirm_order: action === "confirm",
              acknowledge_amount_mismatch: mismatch && acknowledged,
            });
      onDone(res);
    } catch (e) {
      setError(isApiError(e) ? e.message : "Something went wrong.");
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-2">
        <PaymentStatusBadge status={payment.status} />
        <OrderStatusBadge status={payment.order_status} />
      </div>

      <dl className="grid gap-3 text-sm">
        <div className="rounded-lg border p-3">
          <dt className="text-xs text-muted-foreground">{method} transaction ID (TrxID)</dt>
          <dd className="mt-1 flex items-center justify-between gap-2">
            <span className="font-mono text-xl font-bold tracking-wide" data-testid="review-trx">
              {payment.transaction_id}
            </span>
            <CopyButton value={payment.transaction_id} label="TrxID" />
          </dd>
        </div>
        <div className="grid grid-cols-2 gap-3">
          <div className="rounded-lg border p-3">
            <dt className="text-xs text-muted-foreground">Sent from</dt>
            <dd className="font-medium">{payment.sender_phone}</dd>
          </div>
          <div className="rounded-lg border p-3">
            <dt className="text-xs text-muted-foreground">Submitted</dt>
            <dd className="font-medium">{formatDateTime(payment.created_at)}</dd>
          </div>
        </div>
        <div className={mismatch ? "rounded-lg border-2 border-red-400 bg-red-50 p-3" : "rounded-lg border p-3"} data-testid="amount-box">
          <dt className="text-xs text-muted-foreground">Amount paid vs order total</dt>
          <dd className="mt-1 flex flex-wrap items-baseline gap-x-3">
            <span className={mismatch ? "text-xl font-bold text-red-700 tabular-nums" : "text-xl font-bold tabular-nums"}>{formatPaisa(payment.amount_paisa)}</span>
            <span className="text-muted-foreground tabular-nums">of {formatPaisa(payment.order_total_paisa)}</span>
          </dd>
          {mismatch && (
            <p className="mt-1 text-sm font-semibold text-red-700" role="alert">
              Amount mismatch: {diff > 0 ? "+" : "−"}
              {formatPaisa(Math.abs(diff))}
            </p>
          )}
        </div>
        <div className="rounded-lg border p-3">
          <dt className="text-xs text-muted-foreground">Order</dt>
          <dd className="flex items-center justify-between gap-2">
            <span>
              <span className="font-mono font-semibold">{payment.order_number}</span> · {payment.customer_name} ({payment.customer_phone})
            </span>
            <Link href={`/admin/orders/${payment.order_id}`} className="text-primary" aria-label="Open order">
              <ExternalLink className="size-4" />
            </Link>
          </dd>
        </div>
      </dl>

      {payment.screenshot_url ? (
        <a href={payment.screenshot_url} target="_blank" rel="noopener noreferrer" className="block overflow-hidden rounded-lg border">
          {/* eslint-disable-next-line @next/next/no-img-element -- private, cookie-protected file: must not go through the image optimizer */}
          <img src={payment.screenshot_url} alt={`Payment screenshot for ${payment.transaction_id}`} className="max-h-96 w-full object-contain" />
        </a>
      ) : (
        <p className="text-sm text-muted-foreground">No screenshot uploaded.</p>
      )}

      {!pending && (
        <div className="rounded-lg bg-muted p-3 text-sm">
          <p>
            Reviewed by {payment.reviewer_name ?? "—"} on {formatDateTime(payment.reviewed_at)}.
          </p>
          {payment.rejection_reason && <p className="text-destructive">Reason: {payment.rejection_reason}</p>}
          {payment.admin_note && <p className="text-muted-foreground">Note: {payment.admin_note}</p>}
        </div>
      )}

      {pending && (
        <>
          <Alert className="border-amber-300 bg-amber-50 text-amber-950">
            <ShieldCheck className="size-4" />
            <AlertTitle>Check this TrxID in your own {method} account before verifying.</AlertTitle>
            <AlertDescription className="text-amber-900">
              Open your {method} app or statement, find {payment.transaction_id}, and make sure the amount and sender match. Never verify from the
              screenshot alone.
            </AlertDescription>
          </Alert>

          {mismatch && (
            <div className="flex items-start gap-2 rounded-lg border border-red-300 p-3">
              <Checkbox id="ack" checked={acknowledged} onCheckedChange={(v) => setAcknowledged(v === true)} />
              <Label htmlFor="ack" className="text-sm leading-snug font-normal">
                I checked my {method} account: the customer paid {formatPaisa(payment.amount_paisa)} and I still want to accept this payment.
              </Label>
            </div>
          )}

          <div className="space-y-2">
            <Label htmlFor="review-note">Internal note (optional)</Label>
            <Textarea id="review-note" value={note} onChange={(e) => setNote(e.target.value)} maxLength={500} rows={2} />
          </div>

          {error && (
            <Alert variant="destructive" role="alert">
              <AlertTriangle className="size-4" />
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}

          {!rejecting ? (
            <div className="flex flex-wrap gap-2">
              <Button onClick={() => void run("confirm")} disabled={!!busy || (mismatch && !acknowledged)}>
                {busy === "confirm" && <Loader2 className="size-4 animate-spin" aria-hidden />}
                Verify & confirm order
              </Button>
              <Button variant="secondary" onClick={() => void run("verify")} disabled={!!busy || (mismatch && !acknowledged)}>
                {busy === "verify" && <Loader2 className="size-4 animate-spin" aria-hidden />}
                Verify only
              </Button>
              <Button variant="destructive" onClick={() => setRejecting(true)} disabled={!!busy}>
                Reject
              </Button>
            </div>
          ) : (
            <div className="space-y-2 rounded-lg border border-destructive/40 p-3">
              <Label htmlFor="reject-reason">Reason (the customer will see this)</Label>
              <Textarea
                id="reject-reason"
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                maxLength={500}
                rows={2}
                placeholder="e.g. We could not find this TrxID in our bKash account."
              />
              <p className="text-xs text-muted-foreground">Rejecting ends the order and returns its stock.</p>
              <div className="flex gap-2">
                <Button variant="destructive" onClick={() => void run("reject")} disabled={!!busy || reason.trim().length < 3}>
                  {busy === "reject" && <Loader2 className="size-4 animate-spin" aria-hidden />}
                  Reject payment
                </Button>
                <Button variant="outline" onClick={() => setRejecting(false)} disabled={!!busy}>
                  Back
                </Button>
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
}
