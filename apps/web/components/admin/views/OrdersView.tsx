"use client";

import Form from "next/form";
import { useRouter } from "next/navigation";

import { OrderStatusBadge } from "@/components/order/OrderStatusBadge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { useUrlParams } from "@/hooks/use-url-params";
import { adminApi } from "@/lib/admin-api";
import { formatDateTime, METHOD_LABEL } from "@/lib/admin-format";
import { formatPaisa } from "@/lib/money";
import type { AdminOrderRow } from "@/types/admin";
import type { OrderStatus } from "@/types/api";

import { DataTable } from "../DataTable";
import { PageHeader } from "../PageHeader";
import { PaymentStatusBadge } from "../PaymentStatusBadge";

export const ORDER_STATUSES: OrderStatus[] = [
  "PENDING_PAYMENT",
  "PAYMENT_SUBMITTED",
  "PAYMENT_VERIFIED",
  "CONFIRMED",
  "PROCESSING",
  "SHIPPED",
  "DELIVERED",
  "CANCELLED",
  "PAYMENT_REJECTED",
];

export function OrdersView() {
  const router = useRouter();
  const url = useUrlParams();
  const q = url.get("q");
  const status = url.get("status");
  const from = url.get("from");
  const to = url.get("to");
  const list = useAdminQuery(
    `orders?${url.key}`,
    () => adminApi.paged<AdminOrderRow>("/orders", { q, status, from, to, page: url.page, page_size: 20 }),
    true,
  );

  return (
    <>
      <PageHeader title="Orders" description="Search by order number, customer name or phone." />
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <Form
          action=""
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            const value = new FormData(e.currentTarget).get("q");
            url.set({ q: typeof value === "string" ? value.trim() : "" });
          }}
        >
          <Input name="q" defaultValue={q} key={q} placeholder="ORD-… / 017… / name" className="w-60" aria-label="Search orders" />
          <Button type="submit" variant="secondary">
            Search
          </Button>
        </Form>
        <div className="space-y-1">
          <Label htmlFor="status-filter" className="text-xs text-muted-foreground">
            Status
          </Label>
          <Select value={status || "all"} onValueChange={(v) => url.set({ status: v === "all" ? null : v })}>
            <SelectTrigger id="status-filter" className="w-52">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All statuses</SelectItem>
              {ORDER_STATUSES.map((s) => (
                <SelectItem key={s} value={s}>
                  <OrderStatusBadge status={s} />
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-1">
          <Label htmlFor="from" className="text-xs text-muted-foreground">
            From
          </Label>
          <Input id="from" type="date" value={from} onChange={(e) => url.set({ from: e.target.value })} className="w-40" />
        </div>
        <div className="space-y-1">
          <Label htmlFor="to" className="text-xs text-muted-foreground">
            To
          </Label>
          <Input id="to" type="date" value={to} onChange={(e) => url.set({ to: e.target.value })} className="w-40" />
        </div>
        {(q || status || from || to) && (
          <Button variant="ghost" onClick={() => url.set({ q: null, status: null, from: null, to: null })}>
            Clear
          </Button>
        )}
      </div>
      <DataTable
        caption="Orders"
        rows={list.data}
        loading={list.loading}
        error={list.error}
        meta={list.meta}
        rowKey={(o) => o.id}
        onRowClick={(o) => router.push(`/admin/orders/${o.id}`)}
        onPageChange={(p) => url.set({ page: p }, false)}
        empty="No orders match these filters."
        columns={[
          { key: "num", header: "Order", cell: (o) => <span className="font-mono font-semibold">{o.order_number}</span> },
          { key: "date", header: "Placed", cell: (o) => <span className="whitespace-nowrap text-muted-foreground">{formatDateTime(o.created_at)}</span> },
          {
            key: "customer",
            header: "Customer",
            cell: (o) => (
              <div>
                <p className="font-medium">{o.customer_name}</p>
                <p className="text-xs text-muted-foreground">
                  {o.customer_phone} · {o.district}
                </p>
              </div>
            ),
          },
          { key: "items", header: "Items", cell: (o) => o.item_count, className: "text-right" },
          { key: "total", header: "Total", cell: (o) => <span className="font-semibold tabular-nums">{formatPaisa(o.total_paisa)}</span>, className: "text-right" },
          { key: "status", header: "Status", cell: (o) => <OrderStatusBadge status={o.status} /> },
          {
            key: "payment",
            header: "Payment",
            cell: (o) => (
              <div className="flex flex-col items-start gap-1">
                <span className="text-xs text-muted-foreground">{METHOD_LABEL[o.payment_method]}</span>
                {o.payment_status && <PaymentStatusBadge status={o.payment_status} />}
              </div>
            ),
          },
        ]}
      />
    </>
  );
}
