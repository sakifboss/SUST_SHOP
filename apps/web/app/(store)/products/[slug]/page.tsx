import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";

import { PriceDisplay } from "@/components/store/PriceDisplay";
import { ProductGallery } from "@/components/store/ProductGallery";
import { ProductGrid } from "@/components/store/ProductGrid";
import { ProductPurchase } from "@/components/store/ProductPurchase";
import { discountPercent, effectivePrice, formatPaisa } from "@/lib/money";
import { getProduct } from "@/services/catalog";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const product = await getProduct((await params).slug);
  if (!product) return {};
  const description = product.short_description ?? product.description?.slice(0, 160) ?? undefined;
  const image = product.primary_image_url ?? undefined;
  return {
    title: product.name,
    description,
    alternates: { canonical: `/products/${product.slug}` },
    openGraph: { title: product.name, description, type: "website", images: image ? [{ url: image }] : undefined },
  };
}

export default async function ProductPage({ params }: Props) {
  const product = await getProduct((await params).slug);
  if (!product) notFound();

  const t = await getTranslations("product");
  const th = await getTranslations("common");
  const price = effectivePrice(product.regular_price_paisa, product.sale_price_paisa);
  const saving = product.regular_price_paisa - price;
  const lowStock = product.in_stock && product.stock_quantity !== undefined;

  return (
    <div className="mx-auto max-w-7xl space-y-12 px-4 py-6">
      <nav aria-label="Breadcrumb" className="text-sm text-muted-foreground">
        <ol className="flex flex-wrap items-center gap-1">
          <li>
            <Link href="/" className="hover:underline">
              {th("home")}
            </Link>
          </li>
          <li>
            /{" "}
            <Link href={`/categories/${product.category.slug}`} className="hover:underline">
              {product.category.name}
            </Link>
          </li>
          <li aria-current="page" className="line-clamp-1">
            / {product.name}
          </li>
        </ol>
      </nav>

      <div className="grid gap-8 md:grid-cols-2">
        <ProductGallery images={product.images} name={product.name} />
        <div className="space-y-5">
          <div className="space-y-2">
            <h1 className="text-2xl leading-tight font-bold sm:text-3xl">{product.name}</h1>
            {product.sku && <p className="text-xs text-muted-foreground">{t("sku", { sku: product.sku })}</p>}
          </div>
          <div className="space-y-1">
            <PriceDisplay regularPaisa={product.regular_price_paisa} salePaisa={product.sale_price_paisa} size="lg" />
            {saving > 0 && discountPercent(product.regular_price_paisa, product.sale_price_paisa) > 0 && (
              <p className="text-sm text-emerald-700">{t("save", { amount: formatPaisa(saving) })}</p>
            )}
          </div>
          <p
            className={
              !product.in_stock ? "font-medium text-destructive" : lowStock ? "font-medium text-amber-700" : "font-medium text-emerald-700"
            }
          >
            {!product.in_stock ? t("outOfStock") : lowStock ? t("onlyLeft", { count: product.stock_quantity ?? 0 }) : t("inStock")}
          </p>
          {product.short_description && <p className="text-muted-foreground">{product.short_description}</p>}
          <ProductPurchase product={product} />
          {product.description && (
            <section className="space-y-2 border-t pt-5">
              <h2 className="font-semibold">{t("description")}</h2>
              <p className="text-sm leading-relaxed whitespace-pre-line text-muted-foreground">{product.description}</p>
            </section>
          )}
        </div>
      </div>

      {product.related.length > 0 && (
        <section className="space-y-4" aria-label={t("related")}>
          <h2 className="text-xl font-semibold tracking-tight">{t("related")}</h2>
          <ProductGrid products={product.related} />
        </section>
      )}
    </div>
  );
}
