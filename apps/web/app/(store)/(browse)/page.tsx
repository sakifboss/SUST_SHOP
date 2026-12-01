import { ArrowRight, BadgePercent, Truck } from "lucide-react";
import Link from "next/link";
import { getTranslations } from "next-intl/server";

import { CategoryCard } from "@/components/store/CategoryCard";
import { ProductGrid } from "@/components/store/ProductGrid";
import { Button } from "@/components/ui/button";
import { formatPaisa } from "@/lib/money";
import { getCategories, getProducts, getStore, type ProductQuery } from "@/services/catalog";
import type { ProductCard } from "@/types/api";

function Section({ title, href, products, priority }: { title: string; href: string; products: ProductCard[]; priority?: boolean }) {
  if (products.length === 0) return null;
  return (
    <section className="space-y-4" aria-label={title}>
      <div className="flex items-end justify-between gap-4">
        <h2 className="text-xl font-semibold tracking-tight sm:text-2xl">{title}</h2>
        <ViewAll href={href} />
      </div>
      <ProductGrid products={products} priorityCount={priority ? 4 : 0} />
    </section>
  );
}

async function ViewAll({ href }: { href: string }) {
  const t = await getTranslations("common");
  return (
    <Link href={href} className="flex shrink-0 items-center gap-1 text-sm font-medium text-primary hover:underline">
      {t("viewAll")} <ArrowRight className="size-4" aria-hidden />
    </Link>
  );
}

const sections: { key: "bestSelling" | "featured" | "newArrivals" | "discounts"; query: ProductQuery; href: string }[] = [
  { key: "bestSelling", query: { sort: "best_selling" }, href: "/products?sort=best_selling" },
  { key: "featured", query: { featured: true }, href: "/products" },
  { key: "newArrivals", query: { sort: "newest" }, href: "/products" },
  { key: "discounts", query: { on_sale: true }, href: "/products?on_sale=true" },
];

export default async function HomePage() {
  const t = await getTranslations("home");
  const [store, categories, ...lists] = await Promise.all([
    getStore(),
    getCategories(),
    ...sections.map((s) => getProducts({ ...s.query, page_size: 8 })),
  ]);

  return (
    <div className="mx-auto max-w-7xl space-y-12 px-4 py-6 sm:py-8">
      <section className="relative overflow-hidden rounded-2xl bg-gradient-to-br from-emerald-700 via-emerald-600 to-teal-500 px-6 py-10 text-white sm:px-10 sm:py-16">
        <div className="max-w-xl space-y-4">
          <p className="text-sm font-medium tracking-wide text-emerald-100 uppercase">{store.business_name}</p>
          <h1 className="text-3xl leading-tight font-bold sm:text-4xl">{t("heroTitle")}</h1>
          <p className="text-emerald-50">{t("heroBody")}</p>
          <div className="flex flex-wrap gap-3 pt-2">
            <Button asChild size="lg" variant="secondary">
              <Link href="/products">{t("heroCta")}</Link>
            </Button>
            <Button asChild size="lg" variant="outline" className="border-white/60 bg-transparent text-white hover:bg-white/10 hover:text-white">
              <Link href="#categories">{t("heroCategories")}</Link>
            </Button>
          </div>
        </div>
      </section>

      {categories.length > 0 && (
        <section id="categories" className="scroll-mt-32 space-y-4" aria-label={t("categories")}>
          <h2 className="text-xl font-semibold tracking-tight sm:text-2xl">{t("categories")}</h2>
          <ul className="grid grid-cols-3 gap-3 sm:grid-cols-5 lg:grid-cols-9">
            {categories.map((c) => (
              <li key={c.slug}>
                <CategoryCard category={c} />
              </li>
            ))}
          </ul>
        </section>
      )}

      {sections.slice(0, 2).map((s, i) => (
        <Section key={s.key} title={t(s.key)} href={s.href} products={lists[i]?.data ?? []} priority={i === 0} />
      ))}

      <section className="flex flex-col items-start gap-4 rounded-2xl border bg-amber-50 p-6 sm:flex-row sm:items-center sm:justify-between sm:p-8">
        <div className="flex items-start gap-4">
          <Truck className="size-10 shrink-0 text-amber-700" aria-hidden />
          <div>
            <h2 className="text-lg font-semibold">{t("promoTitle")}</h2>
            <p className="text-sm text-muted-foreground">
              {t("promoBody", {
                inside: formatPaisa(store.delivery_charge_inside_dhaka_paisa),
                outside: formatPaisa(store.delivery_charge_outside_dhaka_paisa),
              })}
            </p>
          </div>
        </div>
        <Button asChild>
          <Link href="/products?on_sale=true">
            <BadgePercent className="size-4" aria-hidden /> {t("promoCta")}
          </Link>
        </Button>
      </section>

      {sections.slice(2).map((s, i) => (
        <Section key={s.key} title={t(s.key)} href={s.href} products={lists[i + 2]?.data ?? []} />
      ))}
    </div>
  );
}
