"use client";

import { ShoppingCart } from "lucide-react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { type CartProduct, MAX_QUANTITY, useCartStore } from "@/stores/cart";

interface AddToCartButtonProps {
  product: CartProduct;
  quantity?: number;
  inStock: boolean;
  /** Known stock limit (only when the API exposes it). */
  maxQuantity?: number;
  size?: "sm" | "default" | "lg";
  className?: string;
}

export function AddToCartButton({ product, quantity = 1, inStock, maxQuantity, size = "default", className }: AddToCartButtonProps) {
  const t = useTranslations("product");
  const add = useCartStore((s) => s.add);
  const router = useRouter();

  if (!inStock) {
    return (
      <Button size={size} variant="secondary" disabled className={cn("w-full", className)}>
        {t("outOfStock")}
      </Button>
    );
  }
  return (
    <Button
      size={size}
      className={cn("w-full", className)}
      onClick={() => {
        add(product, quantity, maxQuantity ?? MAX_QUANTITY);
        toast.success(t("added"), {
          description: product.name,
          action: { label: t("viewCart"), onClick: () => router.push("/cart") },
        });
      }}
    >
      <ShoppingCart className="size-4" aria-hidden />
      {t("addToCart")}
    </Button>
  );
}
