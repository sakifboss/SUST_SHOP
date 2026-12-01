"use client";

import { Search } from "lucide-react";
import Form from "next/form";
import { useSearchParams } from "next/navigation";
import { useTranslations } from "next-intl";

import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

/** GET form to /products?q=… (works without JavaScript; next/form adds client navigation). */
export function SearchBar({ className }: { className?: string }) {
  const t = useTranslations("header");
  const params = useSearchParams();
  return (
    <Form action="/products" role="search" className={cn("relative w-full", className)}>
      <label htmlFor="site-search" className="sr-only">
        {t("search")}
      </label>
      <Search className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground" aria-hidden />
      <Input
        id="site-search"
        key={params.get("q") ?? ""}
        type="search"
        name="q"
        defaultValue={params.get("q") ?? ""}
        placeholder={t("searchPlaceholder")}
        maxLength={100}
        className="h-10 pl-9"
      />
    </Form>
  );
}
