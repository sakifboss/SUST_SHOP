import type { ProductSort } from "@/types/api";

export type SearchParams = Record<string, string | string[] | undefined>;

export interface ListingParams {
  q: string;
  sort: ProductSort;
  onSale: boolean;
  page: number;
}

const SORTS: readonly ProductSort[] = ["newest", "price_asc", "price_desc", "best_selling"];

function first(v: string | string[] | undefined): string {
  return (Array.isArray(v) ? v[0] : v)?.trim() ?? "";
}

/** Parses listing query params defensively (bad values fall back to defaults instead of erroring). */
export function parseListingParams(sp: SearchParams): ListingParams {
  const sort = first(sp.sort) as ProductSort;
  const page = Number.parseInt(first(sp.page), 10);
  return {
    q: first(sp.q).slice(0, 100),
    sort: SORTS.includes(sort) ? sort : "newest",
    onSale: first(sp.on_sale) === "true",
    page: Number.isSafeInteger(page) && page >= 1 && page <= 10000 ? page : 1,
  };
}

/** Query params to keep in pagination links. */
export function listingLinkParams(p: ListingParams): Record<string, string | undefined> {
  return {
    q: p.q || undefined,
    sort: p.sort === "newest" ? undefined : p.sort,
    on_sale: p.onSale ? "true" : undefined,
  };
}

export const PAGE_SIZE = 24;
