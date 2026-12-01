import Link from "next/link";
import { useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { effectivePrice } from "@/lib/money";
import type { ProductCard as ProductCardData } from "@/types/api";

import { AddToCartButton } from "./AddToCartButton";
import { PriceDisplay } from "./PriceDisplay";
import { ProductImage } from "./ProductImage";

export function ProductCard({ product, priority }: { product: ProductCardData; priority?: boolean }) {
  const t = useTranslations("product");
  const href = `/products/${product.slug}`;
  const lowStock = product.in_stock && product.stock_quantity !== undefined;
  const availability = !product.in_stock
    ? t("outOfStock")
    : lowStock
      ? t("onlyLeft", { count: product.stock_quantity ?? 0 })
      : t("inStock");

  return (
    <article className="group flex h-full flex-col gap-3 rounded-xl border bg-card p-3 transition-shadow hover:shadow-md">
      <Link href={href} className="relative block" tabIndex={-1} aria-hidden>
        <ProductImage
          src={product.primary_image_url}
          alt={product.name}
          sizes="(min-width: 1024px) 22vw, (min-width: 640px) 30vw, 46vw"
          priority={priority}
          noImageLabel={t("noImage")}
          className="transition-transform group-hover:scale-[1.02]"
        />
        {product.discount_percent > 0 && (
          <Badge variant="destructive" className="absolute top-2 left-2 rounded-sm">
            {t("off", { percent: product.discount_percent })}
          </Badge>
        )}
      </Link>
      <div className="flex flex-1 flex-col gap-1">
        <h3 className="line-clamp-2 text-sm leading-snug font-medium">
          <Link href={href} className="hover:underline">
            {product.name}
          </Link>
        </h3>
        <PriceDisplay regularPaisa={product.regular_price_paisa} salePaisa={product.sale_price_paisa} size="sm" showBadge={false} />
        <p
          className={
            !product.in_stock ? "text-xs text-destructive" : lowStock ? "text-xs text-amber-700" : "text-xs text-emerald-700"
          }
        >
          {availability}
        </p>
      </div>
      <div className="flex flex-col gap-2">
        <AddToCartButton
          size="sm"
          inStock={product.in_stock}
          maxQuantity={product.stock_quantity}
          product={{
            product_id: product.id,
            slug: product.slug,
            name: product.name,
            image_url: product.primary_image_url,
            unit_price_paisa: effectivePrice(product.regular_price_paisa, product.sale_price_paisa),
          }}
        />
        <Link href={href} className="text-center text-xs text-muted-foreground hover:text-foreground hover:underline">
          {t("details")}
        </Link>
      </div>
    </article>
  );
}
