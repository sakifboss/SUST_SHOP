"use client";

import { ArrowLeft, ExternalLink, Loader2 } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { adminApi } from "@/lib/admin-api";
import { toProductRequest } from "@/schemas/product";
import type { AdminCategory, AdminImage, AdminProductDetail } from "@/types/admin";

import { PageHeader } from "../PageHeader";
import { ProductForm } from "../ProductForm";
import { ProductImages } from "../ProductImages";
import { StockPanel } from "../StockPanel";

export function ProductEditorView({ id }: { id?: string }) {
  const router = useRouter();
  const categories = useAdminQuery("categories", () => adminApi.get<AdminCategory[]>("/categories"));
  const product = useAdminQuery(`product-${id ?? "new"}`, () => (id ? adminApi.get<AdminProductDetail>(`/products/${id}`) : Promise.resolve(null)));
  const [images, setImages] = useState<AdminImage[] | null>(null);
  const [stock, setStock] = useState<number | null>(null);

  if (categories.error || product.error) return <p className="text-destructive">{categories.error ?? product.error}</p>;
  if (!categories.data || (id && !product.data)) return <Loader2 className="mx-auto mt-20 size-6 animate-spin text-muted-foreground" aria-label="Loading" />;
  const p = product.data;

  return (
    <div className="space-y-6">
      <Button asChild variant="ghost" size="sm">
        <Link href="/admin/products">
          <ArrowLeft className="size-4" aria-hidden /> Products
        </Link>
      </Button>
      <PageHeader
        title={p ? p.name : "New product"}
        description={p?.is_archived ? "This product is archived and cannot be edited." : undefined}
        actions={
          p &&
          !p.is_archived && (
            <Button asChild variant="outline" size="sm">
              <Link href={`/products/${p.slug}`} target="_blank">
                <ExternalLink className="size-4" aria-hidden /> View in shop
              </Link>
            </Button>
          )
        }
      />
      {!p?.is_archived && (
        <ProductForm
          key={p?.updated_at ?? "new"}
          categories={categories.data}
          product={p ?? undefined}
          onSubmit={async (values) => {
            if (p) {
              await adminApi.put<AdminProductDetail>(`/products/${p.id}`, toProductRequest(values, false));
              toast.success("Product saved");
              product.reload();
            } else {
              const created = await adminApi.post<AdminProductDetail>("/products", toProductRequest(values, true));
              toast.success("Product created — now add images");
              router.replace(`/admin/products/${created.id}/edit`);
            }
          }}
        />
      )}
      {p && !p.is_archived && (
        <div className="grid gap-6 xl:grid-cols-2">
          <ProductImages productId={p.id} images={images ?? p.images} onChange={setImages} />
          <StockPanel productId={p.id} stock={stock ?? p.stock_quantity} onStockChange={setStock} />
        </div>
      )}
    </div>
  );
}
