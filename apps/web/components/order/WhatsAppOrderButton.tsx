"use client";

import { MessageCircle } from "lucide-react";
import { useTranslations } from "next-intl";

import { useHydrated } from "@/hooks/use-hydrated";
import { trackingPath } from "@/lib/order-storage";
import { orderWhatsAppLink, type OrderMessageInput } from "@/lib/whatsapp";

/** Opens WhatsApp with the order message pre-filled (PLAN §10). Never claims the message was sent. */
export function WhatsAppOrderButton({
  number,
  token,
  order,
}: {
  number: string | null;
  token: string;
  order: Omit<OrderMessageInput, "trackUrl">;
}) {
  const t = useTranslations("order");
  const hydrated = useHydrated();
  if (!number) return null;
  // The tracking URL uses the current origin, so it is built after hydration.
  const href = hydrated ? orderWhatsAppLink(number, { ...order, trackUrl: `${window.location.origin}${trackingPath(token)}` }) : undefined;
  return (
    <div className="space-y-1">
      <a
        href={href}
        target="_blank"
        rel="noopener noreferrer"
        aria-disabled={!href}
        className="inline-flex h-11 w-full items-center justify-center gap-2 rounded-lg bg-[#25D366] px-4 text-sm font-semibold text-white hover:bg-[#1ebe5b] sm:w-auto"
      >
        <MessageCircle className="size-5" aria-hidden />
        {t("whatsapp")}
      </a>
      <p className="text-xs text-muted-foreground">{t("whatsappHint")}</p>
    </div>
  );
}
