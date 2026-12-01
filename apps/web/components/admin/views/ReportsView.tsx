"use client";

import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { useUrlParams } from "@/hooks/use-url-params";
import { adminApi } from "@/lib/admin-api";
import { dhakaToday } from "@/lib/admin-format";
import { formatPaisa } from "@/lib/money";
import type { SalesReport, TopProduct } from "@/types/admin";

import { DashboardStatCard } from "../DashboardStatCard";
import { DataTable } from "../DataTable";
import { PageHeader } from "../PageHeader";
import { BarChart3, ShoppingBag, TrendingUp, Wallet } from "lucide-react";

const DEFAULT_DAYS = { day: 30, week: 84, month: 365 } as const;

/** Simple accessible bar chart (no chart library): one bar per period, sales in paisa. */
function SalesChart({ report }: { report: SalesReport }) {
  const max = Math.max(1, ...report.buckets.map((b) => b.sales_paisa));
  return (
    <figure className="rounded-xl border bg-card p-4">
      <figcaption className="mb-3 text-sm font-semibold">Sales per {report.period}</figcaption>
      <div className="flex h-56 items-end gap-1 overflow-x-auto" role="list" aria-label={`Sales per ${report.period}`}>
        {report.buckets.map((b) => (
          <div key={b.period_start} role="listitem" className="group flex h-full min-w-3 flex-1 flex-col justify-end" title={`${b.period_start}: ${formatPaisa(b.sales_paisa)} · ${b.orders} orders`}>
            <div className="w-full rounded-t bg-primary/80 transition-colors group-hover:bg-primary" style={{ height: `${(b.sales_paisa / max) * 100}%`, minHeight: b.sales_paisa > 0 ? 4 : 1 }} />
            <span className="sr-only">
              {b.period_start}: {formatPaisa(b.sales_paisa)}, {b.orders} orders
            </span>
          </div>
        ))}
      </div>
      <div className="mt-2 flex justify-between text-xs text-muted-foreground">
        <span>{report.buckets[0]?.period_start}</span>
        <span>{report.buckets.at(-1)?.period_start}</span>
      </div>
    </figure>
  );
}

export function ReportsView() {
  const url = useUrlParams();
  const period = (url.get("period", "day") as keyof typeof DEFAULT_DAYS) ?? "day";
  const from = url.get("from", dhakaToday(-(DEFAULT_DAYS[period] - 1)));
  const to = url.get("to", dhakaToday());
  const sales = useAdminQuery(`sales-${period}-${from}-${to}`, () => adminApi.get<SalesReport>("/reports/sales", { period, from, to }));
  const top = useAdminQuery(`top-${from}-${to}`, () => adminApi.get<TopProduct[]>("/reports/top-products", { from, to, limit: 10 }));
  const r = sales.data;

  return (
    <>
      <PageHeader title="Reports" description="Sales count orders whose payment was verified (and later). Days are Bangladesh time." />
      <div className="mb-4 flex flex-wrap items-end gap-4">
        <Tabs value={period} onValueChange={(v) => url.set({ period: v, from: null, to: null })}>
          <TabsList>
            <TabsTrigger value="day">Daily</TabsTrigger>
            <TabsTrigger value="week">Weekly</TabsTrigger>
            <TabsTrigger value="month">Monthly</TabsTrigger>
          </TabsList>
        </Tabs>
        <div className="space-y-1">
          <Label htmlFor="r-from" className="text-xs text-muted-foreground">
            From
          </Label>
          <Input id="r-from" type="date" value={from} max={to} onChange={(e) => url.set({ from: e.target.value })} className="w-40" />
        </div>
        <div className="space-y-1">
          <Label htmlFor="r-to" className="text-xs text-muted-foreground">
            To
          </Label>
          <Input id="r-to" type="date" value={to} min={from} onChange={(e) => url.set({ to: e.target.value })} className="w-40" />
        </div>
      </div>
      {sales.error && <p className="mb-4 text-destructive">{sales.error}</p>}
      <div className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <DashboardStatCard label="Orders" value={r ? r.total_orders : "…"} icon={ShoppingBag} />
        <DashboardStatCard label="Sales" value={r ? formatPaisa(r.total_sales_paisa) : "…"} icon={Wallet} hint="Incl. delivery" />
        <DashboardStatCard label="Revenue" value={r ? formatPaisa(r.total_revenue_paisa) : "…"} icon={TrendingUp} hint="Products only" />
        <DashboardStatCard label="Average order" value={r && r.total_orders > 0 ? formatPaisa(Math.round(r.total_sales_paisa / r.total_orders)) : "—"} icon={BarChart3} />
      </div>
      {r && <SalesChart report={r} />}
      <h2 className="mt-8 mb-3 text-lg font-semibold">Top products</h2>
      <DataTable
        caption="Top products"
        rows={top.data}
        error={top.error}
        rowKey={(p) => p.product_id}
        empty="No sales in this period."
        columns={[
          { key: "rank", header: "#", cell: (p) => (top.data?.indexOf(p) ?? 0) + 1 },
          { key: "name", header: "Product", cell: (p) => p.name },
          { key: "qty", header: "Sold", className: "text-right", cell: (p) => <span className="tabular-nums">{p.quantity_sold}</span> },
          { key: "orders", header: "Orders", className: "text-right", cell: (p) => <span className="tabular-nums">{p.orders}</span> },
          { key: "sales", header: "Sales", className: "text-right", cell: (p) => <span className="font-semibold tabular-nums">{formatPaisa(p.sales_paisa)}</span> },
        ]}
      />
    </>
  );
}
