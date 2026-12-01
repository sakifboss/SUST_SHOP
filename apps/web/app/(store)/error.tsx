"use client";

import { AlertTriangle } from "lucide-react";
import Link from "next/link";
import { useTranslations } from "next-intl";
import { useEffect } from "react";

import { EmptyState } from "@/components/store/EmptyState";
import { Button } from "@/components/ui/button";

export default function StoreError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  const t = useTranslations("errors");
  useEffect(() => {
    console.error(error);
  }, [error]);
  return (
    <div className="mx-auto max-w-3xl px-4 py-12">
      <EmptyState icon={AlertTriangle} title={t("genericTitle")} body={t("genericBody")}>
        <div className="flex gap-2">
          <Button onClick={reset}>{t("retry")}</Button>
          <Button asChild variant="outline">
            <Link href="/">{t("goHome")}</Link>
          </Button>
        </div>
      </EmptyState>
    </div>
  );
}
