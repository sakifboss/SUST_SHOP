"use client";

import { useTranslations } from "next-intl";
import { useState } from "react";

import { Label } from "@/components/ui/label";
import { effectivePrice } from "@/lib/money";
import { MAX_QUANTITY } from "@/stores/cart";
import type { ProductDetail } from "@/types/api";

import { AddToCartButton } from "./AddToCartButton";
import { QuantitySelector } from "./QuantitySelector";

/** Quantity + Add to cart on the product page. Max = known stock (if low) or 100. */
export function ProductPurchase({ product }: { product: ProductDetail }) {
  const t = useTranslations("product");
  const max = Math.min(product.stock_quantity ?? MAX_QUANTITY, MAX_QUANTITY);
  const [qty, setQty] = useState(1);

  return (
    <div className="space-y-3">
      {product.in_stock && (
        <div className="flex items-center gap-3">
          <Label>{t("quantity")}</Label>
          <QuantitySelector value={qty} onChange={setQty} max={max} />
        </div>
      )}
      <AddToCartButton
        size="lg"
        quantity={qty}
        inStock={product.in_stock}
        maxQuantity={product.stock_quantity}
        className="sm:w-auto sm:min-w-64"
        product={{
          product_id: product.id,
          slug: product.slug,
          name: product.name,
          image_url: product.primary_image_url,
          unit_price_paisa: effectivePrice(product.regular_price_paisa, product.sale_price_paisa),
        }}
      />
    </div>
  );
}
