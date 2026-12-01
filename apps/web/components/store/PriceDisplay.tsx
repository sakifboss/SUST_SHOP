import { useTranslations } from "next-intl";

import { Badge } from "@/components/ui/badge";
import { discountPercent, effectivePrice, formatPaisa } from "@/lib/money";
import { cn } from "@/lib/utils";

interface PriceDisplayProps {
  regularPaisa: number;
  salePaisa?: number | null;
  size?: "sm" | "md" | "lg";
  showBadge?: boolean;
  className?: string;
}

/** Shows the price a customer pays, the struck-through regular price and the discount (all integer paisa). */
export function PriceDisplay({ regularPaisa, salePaisa, size = "md", showBadge = true, className }: PriceDisplayProps) {
  const t = useTranslations("product");
  const price = effectivePrice(regularPaisa, salePaisa);
  const percent = discountPercent(regularPaisa, salePaisa);
  const onSale = price < regularPaisa;

  return (
    <div className={cn("flex flex-wrap items-baseline gap-x-2 gap-y-1", className)}>
      <span
        data-testid="price"
        className={cn(
          "font-semibold tabular-nums",
          size === "sm" && "text-base",
          size === "md" && "text-lg",
          size === "lg" && "text-3xl",
          onSale && "text-emerald-700",
        )}
      >
        <span className="sr-only">{onSale ? t("salePrice") : t("regularPrice")}: </span>
        {formatPaisa(price)}
      </span>
      {onSale && (
        <>
          <s data-testid="regular-price" className={cn("text-muted-foreground tabular-nums", size === "lg" ? "text-lg" : "text-sm")}>
            <span className="sr-only">{t("regularPrice")}: </span>
            {formatPaisa(regularPaisa)}
          </s>
          {showBadge && percent > 0 && (
            <Badge variant="destructive" className="rounded-sm">
              {t("off", { percent })}
            </Badge>
          )}
        </>
      )}
    </div>
  );
}
