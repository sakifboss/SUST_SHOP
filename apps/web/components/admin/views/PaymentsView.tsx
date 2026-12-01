"use client";

import { toast } from "sonner";

import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { useUrlParams } from "@/hooks/use-url-params";
import { adminApi } from "@/lib/admin-api";
import { formatDateTime, METHOD_LABEL } from "@/lib/admin-format";
import { formatPaisa } from "@/lib/money";
import type { AdminPayment } from "@/types/admin";

import { DataTable } from "../DataTable";
import { PageHeader } from "../PageHeader";
import { PaymentReviewPanel } from "../PaymentReviewPanel";
import { PaymentStatusBadge } from "../PaymentStatusBadge";

const TABS = [
  { value: "PENDING_VERIFICATION", label: "To verify" },
  { value: "VERIFIED", label: "Verified" },
  { value: "REJECTED", label: "Rejected" },
  { value: "all", label: "All" },
] as const;

export function PaymentsView() {
  const url = useUrlParams();
  const status = url.get("status", "PENDING_VERIFICATION");
  const selectedId = url.get("id");
  const list = useAdminQuery(
    `payments?${url.key}`,
    () => adminApi.paged<AdminPayment>("/payments", { status: status === "all" ? undefined : status, page: url.page, page_size: 20 }),
    true,
  );
  const selected = useAdminQuery(`payment-${selectedId}`, () =>
    selectedId ? adminApi.get<AdminPayment>(`/payments/${selectedId}`) : Promise.resolve(null),
  );

  return (
    <>
      <PageHeader title="Payments" description="Customers send money by bKash/Nagad and submit the TrxID. Check each one in your own account." />
      <Tabs value={status} onValueChange={(v) => url.set({ status: v === "PENDING_VERIFICATION" ? null : v, id: null })} className="mb-4">
        <TabsList>
          {TABS.map((t) => (
            <TabsTrigger key={t.value} value={t.value}>
              {t.label}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      <DataTable
        caption="Payments"
        rows={list.data}
        loading={list.loading}
        error={list.error}
        meta={list.meta}
        rowKey={(p) => p.id}
        onRowClick={(p) => url.set({ id: p.id }, false)}
        onPageChange={(p) => url.set({ page: p }, false)}
        empty={status === "PENDING_VERIFICATION" ? "No payments waiting for verification." : "No payments."}
        columns={[
          { key: "trx", header: "TrxID", cell: (p) => <span className="font-mono font-semibold">{p.transaction_id}</span> },
          { key: "method", header: "Method", cell: (p) => METHOD_LABEL[p.method] },
          { key: "order", header: "Order", cell: (p) => <span className="font-mono">{p.order_number}</span> },
          { key: "sender", header: "Sender", cell: (p) => p.sender_phone },
          {
            key: "amount",
            header: "Amount / total",
            className: "text-right",
            cell: (p) => (
              <span className={p.amount_matches ? "tabular-nums" : "font-semibold text-red-600 tabular-nums"}>
                {formatPaisa(p.amount_paisa)} / {formatPaisa(p.order_total_paisa)}
              </span>
            ),
          },
          { key: "status", header: "Status", cell: (p) => <PaymentStatusBadge status={p.status} /> },
          { key: "date", header: "Submitted", cell: (p) => <span className="whitespace-nowrap text-muted-foreground">{formatDateTime(p.created_at)}</span> },
        ]}
      />
      <Sheet open={!!selectedId} onOpenChange={(open) => !open && url.set({ id: null }, false)}>
        <SheetContent className="w-full overflow-y-auto sm:max-w-lg">
          <SheetHeader>
            <SheetTitle>Review payment</SheetTitle>
            <SheetDescription>{selected.data ? `${METHOD_LABEL[selected.data.method]} · ${selected.data.order_number}` : "Loading…"}</SheetDescription>
          </SheetHeader>
          <div className="px-4 pb-6">
            {selected.error && <p className="text-destructive">{selected.error}</p>}
            {selected.data && (
              <PaymentReviewPanel
                key={selected.data.id + selected.data.status}
                payment={selected.data}
                onDone={(p) => {
                  toast.success(p.status === "VERIFIED" ? `Payment verified — order is ${p.order_status.replaceAll("_", " ").toLowerCase()}` : "Payment rejected");
                  selected.reload();
                  list.reload();
                }}
              />
            )}
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
