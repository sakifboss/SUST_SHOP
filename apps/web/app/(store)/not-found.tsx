import { FileQuestion } from "lucide-react";
import Link from "next/link";
import { getTranslations } from "next-intl/server";

import { EmptyState } from "@/components/store/EmptyState";
import { Button } from "@/components/ui/button";

export default async function StoreNotFound() {
  const t = await getTranslations("errors");
  return (
    <div className="mx-auto max-w-3xl px-4 py-12">
      <EmptyState icon={FileQuestion} title={t("notFoundTitle")} body={t("notFoundBody")}>
        <Button asChild>
          <Link href="/">{t("goHome")}</Link>
        </Button>
      </EmptyState>
    </div>
  );
}
