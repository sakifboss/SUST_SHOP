import { useTranslations } from "next-intl";

import { Separator } from "@/components/ui/separator";
import { formatPaisa } from "@/lib/money";

interface CartSummaryProps {
  itemCount: number;
  subtotalPaisa: number;
  deliveryChargePaisa: number | null;
  totalPaisa: number | null;
  children?: React.ReactNode;
}

/** Order summary box. All amounts come from the server quote (integer paisa). */
export function CartSummary({ itemCount, subtotalPaisa, deliveryChargePaisa, totalPaisa, children }: CartSummaryProps) {
  const t = useTranslations("cart");
  return (
    <section aria-labelledby="cart-summary-title" className="space-y-4 rounded-xl border bg-card p-4">
      <h2 id="cart-summary-title" className="text-lg font-semibold">
        {t("summary")}
      </h2>
      <dl className="space-y-2 text-sm">
        <div className="flex justify-between">
          <dt className="text-muted-foreground">
            {t("subtotal")} ({t("items", { count: itemCount })})
          </dt>
          <dd className="tabular-nums" data-testid="summary-subtotal">
            {formatPaisa(subtotalPaisa)}
          </dd>
        </div>
        <div className="flex justify-between">
          <dt className="text-muted-foreground">{t("delivery")}</dt>
          <dd className="tabular-nums" data-testid="summary-delivery">
            {deliveryChargePaisa === null ? "—" : formatPaisa(deliveryChargePaisa)}
          </dd>
        </div>
        <Separator />
        <div className="flex justify-between text-base font-semibold">
          <dt>{t("total")}</dt>
          <dd className="tabular-nums" data-testid="summary-total">
            {totalPaisa === null ? "—" : formatPaisa(totalPaisa)}
          </dd>
        </div>
      </dl>
      {children}
    </section>
  );
}
