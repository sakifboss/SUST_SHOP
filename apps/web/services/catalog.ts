import "server-only";

import { cache } from "react";

import { apiData, apiPaged, isApiError, type Paged, type QueryValue } from "@/lib/api-client";
import type { Category, CategoryDetail, ProductCard, ProductDetail, ProductSort, Store } from "@/types/api";

/** Storefront data is cached briefly (PLAN §3: revalidate ~60 s). */
const REVALIDATE = 60;

export const getStore = cache(async (): Promise<Store> => apiData<Store>("/api/v1/store", { next: { revalidate: 30 } }));

/**
 * Uncached settings for pages where a stale value is wrong, not just old:
 * checkout must show exactly the payment methods and open/closed state the owner set now.
 */
export const getStoreFresh = cache(async (): Promise<Store> => apiData<Store>("/api/v1/store", { cache: "no-store" }));

export const getCategories = cache(
  async (): Promise<Category[]> => apiData<Category[]>("/api/v1/categories", { next: { revalidate: REVALIDATE } }),
);

/** Returns null for unknown or hidden categories. */
export const getCategory = cache(async (slug: string): Promise<CategoryDetail | null> => {
  try {
    return await apiData<CategoryDetail>(`/api/v1/categories/${encodeURIComponent(slug)}`, { next: { revalidate: REVALIDATE } });
  } catch (e) {
    if (isApiError(e) && e.status === 404) return null;
    throw e;
  }
});

/** Returns null for unknown or hidden products. */
export const getProduct = cache(async (slug: string): Promise<ProductDetail | null> => {
  try {
    return await apiData<ProductDetail>(`/api/v1/products/${encodeURIComponent(slug)}`, { next: { revalidate: REVALIDATE } });
  } catch (e) {
    if (isApiError(e) && e.status === 404) return null;
    throw e;
  }
});

export interface ProductQuery {
  q?: string;
  category?: string;
  sort?: ProductSort;
  on_sale?: boolean;
  featured?: boolean;
  page?: number;
  page_size?: number;
}

export async function getProducts(query: ProductQuery): Promise<Paged<ProductCard>> {
  const q: Record<string, QueryValue> = {
    q: query.q,
    category: query.category,
    sort: query.sort,
    on_sale: query.on_sale ? true : undefined,
    featured: query.featured ? true : undefined,
    page: query.page,
    page_size: query.page_size,
  };
  return apiPaged<ProductCard>("/api/v1/products", { query: q, next: { revalidate: REVALIDATE } });
}
