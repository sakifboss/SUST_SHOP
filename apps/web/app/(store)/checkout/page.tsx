import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";

import { CheckoutForm } from "@/components/checkout/CheckoutForm";
import { getStoreFresh } from "@/services/catalog";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("checkout");
  return { title: t("title"), robots: { index: false, follow: false } };
}

export default async function CheckoutPage() {
  const t = await getTranslations("checkout");
  const store = await getStoreFresh();
  return (
    <div className="mx-auto max-w-7xl space-y-5 px-4 py-6">
      <h1 className="text-2xl font-bold tracking-tight">{t("title")}</h1>
      <CheckoutForm methods={store.payment_methods} storeOpen={store.store_open} />
    </div>
  );
}
