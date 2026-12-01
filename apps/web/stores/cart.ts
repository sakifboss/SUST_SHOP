import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";

import type { District } from "@/lib/districts";

/** Max quantity per product (PLAN §6.1). */
export const MAX_QUANTITY = 100;

/**
 * A cart line. unit_price_paisa is a display snapshot only: the server always
 * re-prices the cart (quote / order) from the database.
 */
export interface CartItem {
  product_id: number;
  slug: string;
  name: string;
  image_url: string | null;
  unit_price_paisa: number;
  quantity: number;
}

export type CartProduct = Omit<CartItem, "quantity">;

interface CartState {
  items: CartItem[];
  /** Last district chosen on the cart page (prefills checkout). */
  district: District | null;
  /** Adds qty of a product, merging with an existing line. max caps the line (e.g. known stock). */
  add: (product: CartProduct, qty?: number, max?: number) => void;
  remove: (productId: number) => void;
  setQuantity: (productId: number, qty: number) => void;
  increase: (productId: number) => void;
  decrease: (productId: number) => void;
  /** Updates the snapshot (price/name/slug/image) from server data. */
  syncProduct: (productId: number, patch: Partial<CartProduct>) => void;
  setDistrict: (district: District | null) => void;
  clear: () => void;
}

function clamp(qty: number, max = MAX_QUANTITY): number {
  const limit = Math.min(Math.max(1, Math.floor(max)), MAX_QUANTITY);
  if (!Number.isFinite(qty)) return 1;
  return Math.min(Math.max(1, Math.floor(qty)), limit);
}

export const useCartStore = create<CartState>()(
  persist(
    (set) => ({
      items: [],
      district: null,
      add: (product, qty = 1, max) =>
        set((state) => {
          const existing = state.items.find((i) => i.product_id === product.product_id);
          if (existing) {
            return {
              items: state.items.map((i) =>
                i.product_id === product.product_id ? { ...i, ...product, quantity: clamp(i.quantity + qty, max) } : i,
              ),
            };
          }
          return { items: [...state.items, { ...product, quantity: clamp(qty, max) }] };
        }),
      remove: (productId) => set((state) => ({ items: state.items.filter((i) => i.product_id !== productId) })),
      setQuantity: (productId, qty) =>
        set((state) => ({
          items: state.items.map((i) => (i.product_id === productId ? { ...i, quantity: clamp(qty) } : i)),
        })),
      increase: (productId) =>
        set((state) => ({
          items: state.items.map((i) => (i.product_id === productId ? { ...i, quantity: clamp(i.quantity + 1) } : i)),
        })),
      decrease: (productId) =>
        set((state) => ({
          items: state.items.map((i) => (i.product_id === productId ? { ...i, quantity: clamp(i.quantity - 1) } : i)),
        })),
      syncProduct: (productId, patch) =>
        set((state) => ({
          items: state.items.map((i) => (i.product_id === productId ? { ...i, ...patch, product_id: productId } : i)),
        })),
      setDistrict: (district) => set({ district }),
      clear: () => set({ items: [] }),
    }),
    {
      name: "bdshop-cart",
      version: 1,
      storage: createJSONStorage(() => localStorage),
      partialize: (state) => ({ items: state.items, district: state.district }),
    },
  ),
);

export function cartCount(items: CartItem[]): number {
  return items.reduce((n, i) => n + i.quantity, 0);
}

/** Estimated subtotal from snapshots (integer paisa). The server total is authoritative. */
export function cartSubtotal(items: CartItem[]): number {
  return items.reduce((sum, i) => sum + i.unit_price_paisa * i.quantity, 0);
}
