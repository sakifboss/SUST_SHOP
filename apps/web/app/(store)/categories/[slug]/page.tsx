import { PackageOpen } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { getTranslations } from "next-intl/server";

import { EmptyState } from "@/components/store/EmptyState";
import { ListingControls } from "@/components/store/ListingControls";
import { Pagination } from "@/components/store/Pagination";
import { ProductGrid } from "@/components/store/ProductGrid";
import { Button } from "@/components/ui/button";
import { listingLinkParams, PAGE_SIZE, parseListingParams, type SearchParams } from "@/lib/listing";
import { getCategory, getProducts } from "@/services/catalog";

type Props = { params: Promise<{ slug: string }>; searchParams: Promise<SearchParams> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const category = await getCategory((await params).slug);
  if (!category) return {};
  return { title: category.name, description: category.description ?? undefined };
}

export default async function CategoryPage({ params, searchParams }: Props) {
  const { slug } = await params;
  const category = await getCategory(slug);
  if (!category) notFound();

  const t = await getTranslations("listing");
  const tc = await getTranslations("category");
  const th = await getTranslations("common");
  const listing = parseListingParams(await searchParams);
  const result = await getProducts({ category: slug, sort: listing.sort, on_sale: listing.onSale, page: listing.page, page_size: PAGE_SIZE });
  const parentSlug = category.parent?.slug;

  return (
    <div className="mx-auto max-w-7xl space-y-5 px-4 py-6">
      <nav aria-label="Breadcrumb" className="text-sm text-muted-foreground">
        <ol className="flex flex-wrap items-center gap-1">
          <li>
            <Link href="/" className="hover:underline">
              {th("home")}
            </Link>
          </li>
          {category.parent && (
            <li>
              / {" "}
              <Link href={`/categories/${category.parent.slug}`} className="hover:underline">
                {category.parent.name}
              </Link>
            </li>
          )}
          <li aria-current="page">/ {category.name}</li>
        </ol>
      </nav>

      <div className="space-y-1">
        <h1 className="text-2xl font-bold tracking-tight">{category.name}</h1>
        {category.description && <p className="text-muted-foreground">{category.description}</p>}
        <p className="text-sm text-muted-foreground">{t("results", { count: result.meta.total })}</p>
      </div>

      {(category.children.length > 0 || parentSlug) && (
        <nav aria-label={tc("subcategories")} className="-mx-4 overflow-x-auto px-4">
          <ul className="flex gap-2 text-sm">
            {parentSlug && (
              <li className="shrink-0">
                <Link href={`/categories/${parentSlug}`} className="block whitespace-nowrap rounded-full border px-3 py-1.5 hover:bg-accent">
                  {tc("all")}
                </Link>
              </li>
            )}
            {!parentSlug && (
              <li className="shrink-0">
                <span className="block whitespace-nowrap rounded-full border border-primary bg-primary px-3 py-1.5 text-primary-foreground">{tc("all")}</span>
              </li>
            )}
            {category.children.map((c) => (
              <li key={c.slug} className="shrink-0">
                <Link href={`/categories/${c.slug}`} className="block whitespace-nowrap rounded-full border px-3 py-1.5 hover:bg-accent">
                  {c.name}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
      )}

      <ListingControls sort={listing.sort} onSale={listing.onSale} />

      {result.data.length === 0 ? (
        <EmptyState icon={PackageOpen} title={t("noResults")} body={t("noResultsHint")}>
          <Button asChild variant="outline">
            <Link href="/products">{t("allCategories")}</Link>
          </Button>
        </EmptyState>
      ) : (
        <>
          <ProductGrid products={result.data} priorityCount={4} />
          <Pagination
            page={result.meta.page}
            totalPages={result.meta.total_pages}
            basePath={`/categories/${slug}`}
            params={listingLinkParams({ ...listing, q: "" })}
          />
        </>
      )}
    </div>
  );
}
