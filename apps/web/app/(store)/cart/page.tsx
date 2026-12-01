import { AlertTriangle } from "lucide-react";
import type { Metadata } from "next";
import { getTranslations } from "next-intl/server";

import { CartView } from "@/components/store/CartView";
import { Alert, AlertDescription } from "@/components/ui/alert";

export async function generateMetadata(): Promise<Metadata> {
  const t = await getTranslations("cart");
  return { title: t("title"), robots: { index: false } };
}

export default async function CartPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const t = await getTranslations("cart");
  const tc = await getTranslations("checkout");
  // Set by checkout when stock or availability changed while ordering.
  const changed = (await searchParams).changed === "1";
  return (
    <div className="mx-auto max-w-7xl space-y-5 px-4 py-6">
      <h1 className="text-2xl font-bold tracking-tight">{t("title")}</h1>
      {changed && (
        <Alert variant="destructive" role="alert">
          <AlertTriangle className="size-4" />
          <AlertDescription>{tc("cartChanged")}</AlertDescription>
        </Alert>
      )}
      <CartView />
    </div>
  );
}
