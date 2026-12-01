"use client";

import { AlertTriangle, CheckCircle2, Clock, CreditCard, Package, ShoppingBag, TrendingUp, Wallet } from "lucide-react";
import Link from "next/link";

import { OrderStatusBadge } from "@/components/order/OrderStatusBadge";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { adminApi } from "@/lib/admin-api";
import { formatDateTime, METHOD_LABEL } from "@/lib/admin-format";
import { formatPaisa } from "@/lib/money";
import type { AdminOrderRow, AdminPayment, DashboardStats } from "@/types/admin";

import { DashboardStatCard } from "../DashboardStatCard";
import { PageHeader } from "../PageHeader";

export function DashboardView() {
  const stats = useAdminQuery("stats", () => adminApi.get<DashboardStats>("/dashboard/stats"));
  const orders = useAdminQuery("recent-orders", () => adminApi.paged<AdminOrderRow>("/orders", { page_size: 6 }), true);
  const payments = useAdminQuery(
    "pending-payments",
    () => adminApi.paged<AdminPayment>("/payments", { status: "PENDING_VERIFICATION", page_size: 6 }),
    true,
  );
  const s = stats.data;
  const n = (v: number | undefined) => (v === undefined ? "…" : v.toLocaleString("en-US"));

  return (
    <>
      <PageHeader title="Dashboard" description="Overview of your shop." />
      {stats.error && <p className="mb-4 text-sm text-destructive">{stats.error}</p>}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <DashboardStatCard label="Total orders" value={n(s?.total_orders)} icon={ShoppingBag} href="/admin/orders" />
        <DashboardStatCard label="Total sales" value={s ? formatPaisa(s.total_sales_paisa) : "…"} icon={Wallet} hint="Verified and later, incl. delivery" />
        <DashboardStatCard label="Revenue" value={s ? formatPaisa(s.revenue_paisa) : "…"} icon={TrendingUp} hint="Products only, no delivery" />
        <DashboardStatCard label="Pending orders" value={n(s?.pending_orders)} icon={Clock} href="/admin/orders" />
        <DashboardStatCard
          label="Payments to verify"
          value={n(s?.pending_payment_verifications)}
          icon={CreditCard}
          href="/admin/payments"
          tone={s && s.pending_payment_verifications > 0 ? "warning" : "default"}
        />
        <DashboardStatCard label="Completed orders" value={n(s?.completed_orders)} icon={CheckCircle2} tone="success" />
        <DashboardStatCard label="Products" value={n(s?.total_products)} icon={Package} href="/admin/products" />
        <DashboardStatCard
          label="Low stock"
          value={n(s?.low_stock_products)}
          icon={AlertTriangle}
          href="/admin/products?low_stock=true"
          tone={s && s.low_stock_products > 0 ? "warning" : "default"}
        />
      </div>

      <div className="mt-6 grid gap-6 xl:grid-cols-2">
        <section className="rounded-xl border bg-card">
          <div className="flex items-center justify-between border-b px-4 py-3">
            <h2 className="font-semibold">Recent orders</h2>
            <Link href="/admin/orders" className="text-sm text-primary hover:underline">
              All orders
            </Link>
          </div>
          <ul className="divide-y">
            {orders.data?.length === 0 && <li className="p-4 text-sm text-muted-foreground">No orders yet.</li>}
            {orders.data?.map((o) => (
              <li key={o.id}>
                <Link href={`/admin/orders/${o.id}`} className="flex items-center justify-between gap-3 px-4 py-3 hover:bg-accent">
                  <div className="min-w-0">
                    <p className="font-mono text-sm font-semibold">{o.order_number}</p>
                    <p className="truncate text-xs text-muted-foreground">
                      {o.customer_name} · {formatDateTime(o.created_at)}
                    </p>
                  </div>
                  <div className="flex shrink-0 flex-col items-end gap-1">
                    <span className="text-sm font-semibold tabular-nums">{formatPaisa(o.total_paisa)}</span>
                    <OrderStatusBadge status={o.status} />
                  </div>
                </Link>
              </li>
            ))}
          </ul>
        </section>
        <section className="rounded-xl border bg-card">
          <div className="flex items-center justify-between border-b px-4 py-3">
            <h2 className="font-semibold">Payments waiting for verification</h2>
            <Link href="/admin/payments" className="text-sm text-primary hover:underline">
              Review
            </Link>
          </div>
          <ul className="divide-y">
            {payments.data?.length === 0 && <li className="p-4 text-sm text-muted-foreground">Nothing to verify. 🎉</li>}
            {payments.data?.map((p) => (
              <li key={p.id}>
                <Link href={`/admin/payments?id=${p.id}`} className="flex items-center justify-between gap-3 px-4 py-3 hover:bg-accent">
                  <div className="min-w-0">
                    <p className="font-mono text-sm font-semibold">{p.transaction_id}</p>
                    <p className="truncate text-xs text-muted-foreground">
                      {METHOD_LABEL[p.method]} · {p.order_number} · {formatDateTime(p.created_at)}
                    </p>
                  </div>
                  <span className={p.amount_matches ? "text-sm font-semibold tabular-nums" : "text-sm font-semibold text-red-600 tabular-nums"}>
                    {formatPaisa(p.amount_paisa)}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </>
  );
}
