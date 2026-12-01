import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";

import { SuccessView } from "@/components/order/SuccessView";
import { getStore } from "@/services/catalog";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("order");
  return { title: t("successTitle"), robots: { index: false, follow: false } };
}

export default async function OrderSuccessPage() {
  const store = await getStore();
  return (
    <div className="px-4 py-8">
      <SuccessView whatsappNumber={store.whatsapp_number} />
    </div>
  );
}
