import { PackageX } from "lucide-react";
import Link from "next/link";
import { getTranslations } from "next-intl/server";

import { EmptyState } from "@/components/store/EmptyState";
import { Button } from "@/components/ui/button";

export default async function ProductNotFound() {
  const t = await getTranslations("errors");
  const tl = await getTranslations("listing");
  return (
    <div className="mx-auto max-w-3xl px-4 py-12">
      <EmptyState icon={PackageX} title={t("productNotFoundTitle")} body={t("productNotFoundBody")}>
        <Button asChild>
          <Link href="/products">{tl("title")}</Link>
        </Button>
      </EmptyState>
    </div>
  );
}
