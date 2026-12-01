import { MapPin, MessageCircle, Phone } from "lucide-react";
import Link from "next/link";
import { useTranslations } from "next-intl";

import { whatsappLink } from "@/lib/whatsapp";
import type { Category, Store } from "@/types/api";

const methodLabel = { BKASH: "bKash", NAGAD: "Nagad" } as const;

export function Footer({ store, categories }: { store: Store; categories: Category[] }) {
  const t = useTranslations("footer");
  const th = useTranslations("header");
  const tw = useTranslations("whatsapp");
  return (
    <footer className="mt-12 border-t bg-muted/40">
      <div className="mx-auto grid max-w-7xl gap-8 px-4 py-10 sm:grid-cols-2 lg:grid-cols-4">
        <div className="space-y-2">
          <p className="text-lg font-semibold">{store.business_name}</p>
          <p className="text-sm text-muted-foreground">{t("about")}</p>
        </div>
        <div className="space-y-2 text-sm">
          <p className="font-semibold">{t("contact")}</p>
          {store.contact_phone && (
            <p className="flex items-center gap-2">
              <Phone className="size-4 text-muted-foreground" aria-hidden />
              <span className="sr-only">{t("phone")}: </span>
              <a href={`tel:${store.contact_phone}`} className="hover:underline">
                {store.contact_phone}
              </a>
            </p>
          )}
          {store.whatsapp_number && (
            <p className="flex items-center gap-2">
              <MessageCircle className="size-4 text-muted-foreground" aria-hidden />
              <a href={whatsappLink(store.whatsapp_number)} target="_blank" rel="noopener noreferrer" className="hover:underline">
                {tw("chat")}
              </a>
            </p>
          )}
          {store.address && (
            <p className="flex items-start gap-2">
              <MapPin className="mt-0.5 size-4 shrink-0 text-muted-foreground" aria-hidden />
              <span className="sr-only">{t("address")}: </span>
              <span>{store.address}</span>
            </p>
          )}
        </div>
        <div className="space-y-2 text-sm">
          <p className="font-semibold">{t("links")}</p>
          <ul className="space-y-1.5">
            <li>
              <Link href="/products" className="text-muted-foreground hover:text-foreground hover:underline">
                {th("allProducts")}
              </Link>
            </li>
            {categories.slice(0, 6).map((c) => (
              <li key={c.slug}>
                <Link href={`/categories/${c.slug}`} className="text-muted-foreground hover:text-foreground hover:underline">
                  {c.name}
                </Link>
              </li>
            ))}
          </ul>
        </div>
        <div className="space-y-2 text-sm">
          <p className="font-semibold">{t("payments")}</p>
          <div className="flex gap-2">
            {store.payment_methods.map((m) => (
              <span key={m.method} className="rounded-md border bg-background px-2.5 py-1 font-medium">
                {methodLabel[m.method]}
              </span>
            ))}
          </div>
          <p className="text-muted-foreground">{t("paymentNote")}</p>
        </div>
      </div>
      <p className="border-t px-4 pt-4 pb-20 text-center text-xs text-muted-foreground sm:pb-4">
        {t("rights", { year: new Date().getFullYear(), name: store.business_name })}
      </p>
    </footer>
  );
}
