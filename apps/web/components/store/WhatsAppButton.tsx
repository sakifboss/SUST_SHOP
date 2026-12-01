import { MessageCircle } from "lucide-react";
import { useTranslations } from "next-intl";

import { whatsappLink } from "@/lib/whatsapp";

/** Floating click-to-chat button (wa.me). Hidden when no WhatsApp number is configured. */
export function WhatsAppButton({ number }: { number: string | null }) {
  const t = useTranslations("whatsapp");
  if (!number) return null;
  return (
    <a
      href={whatsappLink(number)}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={t("chat")}
      title={t("chat")}
      className="fixed right-3 bottom-3 z-40 flex size-12 sm:right-4 sm:bottom-4 sm:size-14 items-center justify-center rounded-full bg-[#25D366] text-white shadow-lg transition-transform hover:scale-105 focus-visible:ring-4 focus-visible:ring-[#25D366]/40 focus-visible:outline-none"
    >
      <MessageCircle className="size-6 sm:size-7" aria-hidden />
    </a>
  );
}
