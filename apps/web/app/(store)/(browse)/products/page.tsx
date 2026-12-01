import { SearchX } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { getTranslations } from "next-intl/server";

import { EmptyState } from "@/components/store/EmptyState";
import { ListingControls } from "@/components/store/ListingControls";
import { Pagination } from "@/components/store/Pagination";
import { ProductGrid } from "@/components/store/ProductGrid";
import { Button } from "@/components/ui/button";
import { listingLinkParams, PAGE_SIZE, parseListingParams, type SearchParams } from "@/lib/listing";
import { getCategories, getProducts } from "@/services/catalog";

type Props = { searchParams: Promise<SearchParams> };

export async function generateMetadata({ searchParams }: Props): Promise<Metadata> {
  const t = await getTranslations("listing");
  const { q } = parseListingParams(await searchParams);
  return { title: q ? t("searchTitle", { q }) : t("title") };
}

export default async function ProductsPage({ searchParams }: Props) {
  const t = await getTranslations("listing");
  const params = parseListingParams(await searchParams);
  const [result, categories] = await Promise.all([
    getProducts({ q: params.q || undefined, sort: params.sort, on_sale: params.onSale, page: params.page, page_size: PAGE_SIZE }),
    getCategories(),
  ]);

  return (
    <div className="mx-auto max-w-7xl space-y-5 px-4 py-6">
      <div className="space-y-1">
        <h1 className="text-2xl font-bold tracking-tight">{params.q ? t("searchTitle", { q: params.q }) : t("title")}</h1>
        <p className="text-sm text-muted-foreground">{t("results", { count: result.meta.total })}</p>
      </div>

      <nav aria-label={t("allCategories")} className="-mx-4 overflow-x-auto px-4">
        <ul className="flex gap-2 text-sm">
          <li className="shrink-0">
            <span className="block whitespace-nowrap rounded-full border border-primary bg-primary px-3 py-1.5 text-primary-foreground">{t("allCategories")}</span>
          </li>
          {categories.map((c) => (
            <li key={c.slug} className="shrink-0">
              <Link href={`/categories/${c.slug}`} className="block whitespace-nowrap rounded-full border px-3 py-1.5 hover:bg-accent">
                {c.name}
              </Link>
            </li>
          ))}
        </ul>
      </nav>

      <ListingControls sort={params.sort} onSale={params.onSale} />

      {result.data.length === 0 ? (
        <EmptyState icon={SearchX} title={t("noResults")} body={t("noResultsHint")}>
          <Button asChild variant="outline">
            <Link href="/products">{t("clearFilters")}</Link>
          </Button>
        </EmptyState>
      ) : (
        <>
          <ProductGrid products={result.data} priorityCount={4} />
          <Pagination page={result.meta.page} totalPages={result.meta.total_pages} basePath="/products" params={listingLinkParams(params)} />
        </>
      )}
    </div>
  );
}
