import { PAYMENT_STATUS_LABEL } from "@/lib/admin-format";
import { cn } from "@/lib/utils";
import type { PaymentStatus } from "@/types/api";

const STYLE: Record<PaymentStatus, string> = {
  PENDING_VERIFICATION: "bg-amber-100 text-amber-900 border-amber-200",
  VERIFIED: "bg-emerald-100 text-emerald-900 border-emerald-200",
  REJECTED: "bg-red-100 text-red-900 border-red-200",
};

export function PaymentStatusBadge({ status }: { status: PaymentStatus }) {
  return (
    <span className={cn("inline-flex rounded-full border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap", STYLE[status])}>
      {PAYMENT_STATUS_LABEL[status]}
    </span>
  );
}
