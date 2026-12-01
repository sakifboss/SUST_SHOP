"use client";

import { ImageOff, Plus } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { useUrlParams } from "@/hooks/use-url-params";
import { adminApi } from "@/lib/admin-api";
import { formatPaisa } from "@/lib/money";
import type { AdminCategory, AdminProduct } from "@/types/admin";

import { ConfirmationDialog } from "../ConfirmationDialog";
import { DataTable } from "../DataTable";
import { PageHeader } from "../PageHeader";

export function ProductsView() {
  const router = useRouter();
  const url = useUrlParams();
  const q = url.get("q");
  const status = url.get("status");
  const category = url.get("category_id");
  const lowStock = url.get("low_stock") === "true";
  const [archive, setArchive] = useState<AdminProduct | null>(null);
  const list = useAdminQuery(
    `products?${url.key}`,
    () =>
      adminApi.paged<AdminProduct>("/products", {
        q,
        status,
        category_id: category,
        low_stock: lowStock || undefined,
        sort: url.get("sort", "newest"),
        page: url.page,
        page_size: 20,
      }),
    true,
  );
  const categories = useAdminQuery("categories", () => adminApi.get<AdminCategory[]>("/categories"));

  return (
    <>
      <PageHeader
        title="Products"
        actions={
          <Button asChild>
            <Link href="/admin/products/create">
              <Plus className="size-4" aria-hidden /> New product
            </Link>
          </Button>
        }
      />
      <div className="mb-4 flex flex-wrap items-end gap-3">
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            const v = new FormData(e.currentTarget).get("q");
            url.set({ q: typeof v === "string" ? v.trim() : "" });
          }}
        >
          <Input name="q" defaultValue={q} key={q} placeholder="Name, SKU or slug" className="w-56" aria-label="Search products" />
          <Button type="submit" variant="secondary">
            Search
          </Button>
        </form>
        <div className="space-y-1">
          <Label className="text-xs text-muted-foreground" htmlFor="cat-filter">
            Category
          </Label>
          <Select value={category || "all"} onValueChange={(v) => url.set({ category_id: v === "all" ? null : v })}>
            <SelectTrigger id="cat-filter" className="w-48">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All categories</SelectItem>
              {categories.data?.map((c) => (
                <SelectItem key={c.id} value={String(c.id)}>
                  {c.parent_id ? `— ${c.name}` : c.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <div className="space-y-1">
          <Label className="text-xs text-muted-foreground" htmlFor="status-filter">
            Status
          </Label>
          <Select value={status || "live"} onValueChange={(v) => url.set({ status: v === "live" ? null : v })}>
            <SelectTrigger id="status-filter" className="w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="live">Not archived</SelectItem>
              <SelectItem value="active">Active</SelectItem>
              <SelectItem value="inactive">Hidden</SelectItem>
              <SelectItem value="archived">Archived</SelectItem>
              <SelectItem value="all">All</SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="flex items-center gap-2 pb-2">
          <Checkbox id="low" checked={lowStock} onCheckedChange={(v) => url.set({ low_stock: v === true ? "true" : null })} />
          <Label htmlFor="low">Low stock only</Label>
        </div>
      </div>
      <DataTable
        caption="Products"
        rows={list.data}
        loading={list.loading}
        error={list.error}
        meta={list.meta}
        rowKey={(p) => p.id}
        onPageChange={(p) => url.set({ page: p }, false)}
        empty="No products found."
        columns={[
          {
            key: "img",
            header: <span className="sr-only">Image</span>,
            cell: (p) =>
              p.primary_image_url ? (
                // eslint-disable-next-line @next/next/no-img-element -- small admin thumbnail
                <img src={p.primary_image_url} alt="" className="size-10 rounded-md border object-cover" />
              ) : (
                <div className="flex size-10 items-center justify-center rounded-md border bg-muted">
                  <ImageOff className="size-4 text-muted-foreground" aria-hidden />
                </div>
              ),
          },
          {
            key: "name",
            header: "Product",
            cell: (p) => (
              <div>
                <Link href={`/admin/products/${p.id}/edit`} className="font-medium hover:underline">
                  {p.name}
                </Link>
                <p className="text-xs text-muted-foreground">
                  {p.category.name}
                  {p.sku ? ` · ${p.sku}` : ""}
                </p>
              </div>
            ),
          },
          {
            key: "price",
            header: "Price",
            className: "text-right",
            cell: (p) => (
              <div className="tabular-nums">
                {p.sale_price_paisa ? (
                  <>
                    <span className="font-semibold text-emerald-700">{formatPaisa(p.sale_price_paisa)}</span>{" "}
                    <s className="text-xs text-muted-foreground">{formatPaisa(p.regular_price_paisa)}</s>
                  </>
                ) : (
                  formatPaisa(p.regular_price_paisa)
                )}
              </div>
            ),
          },
          {
            key: "stock",
            header: "Stock",
            className: "text-right",
            cell: (p) => (
              <span className="inline-flex items-center gap-2 tabular-nums">
                {p.stock_quantity}
                {p.is_low_stock && (
                  <Badge variant="destructive" className="rounded-sm">
                    {p.stock_quantity === 0 ? "Out" : "Low"}
                  </Badge>
                )}
              </span>
            ),
          },
          {
            key: "status",
            header: "Status",
            cell: (p) => (
              <div className="flex flex-wrap gap-1">
                {p.is_archived ? (
                  <Badge variant="outline">Archived</Badge>
                ) : p.is_active ? (
                  <Badge className="bg-emerald-600">Active</Badge>
                ) : (
                  <Badge variant="secondary">Hidden</Badge>
                )}
                {p.is_featured && <Badge variant="outline">Featured</Badge>}
              </div>
            ),
          },
          {
            key: "actions",
            header: <span className="sr-only">Actions</span>,
            className: "text-right",
            cell: (p) =>
              !p.is_archived && (
                <div className="flex justify-end gap-2">
                  <Button size="sm" variant="outline" onClick={() => router.push(`/admin/products/${p.id}/edit`)}>
                    Edit
                  </Button>
                  <Button size="sm" variant="ghost" className="text-destructive" onClick={() => setArchive(p)}>
                    Archive
                  </Button>
                </div>
              ),
          },
        ]}
      />
      <ConfirmationDialog
        open={archive !== null}
        onOpenChange={(o) => !o && setArchive(null)}
        title={`Archive “${archive?.name ?? ""}”?`}
        description="Archived products disappear from the shop. Past orders keep their details."
        confirmLabel="Archive"
        destructive
        onConfirm={async () => {
          if (!archive) return;
          await adminApi.delete(`/products/${archive.id}`);
          toast.success("Product archived");
          list.reload();
        }}
      />
    </>
  );
}
