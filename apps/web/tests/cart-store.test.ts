import { beforeEach, describe, expect, it } from "vitest";

import { cartCount, cartSubtotal, type CartProduct, MAX_QUANTITY, useCartStore } from "@/stores/cart";

const rice: CartProduct = { product_id: 1, slug: "rice", name: "Rice", image_url: null, unit_price_paisa: 42000 };
const oil: CartProduct = { product_id: 2, slug: "oil", name: "Oil", image_url: "/uploads/x.png", unit_price_paisa: 19000 };

const state = () => useCartStore.getState();

beforeEach(() => {
  state().clear();
  state().setDistrict(null);
});

describe("cart store", () => {
  it("adds and merges the same product", () => {
    state().add(rice);
    state().add(rice, 2);
    state().add(oil);
    expect(state().items).toHaveLength(2);
    expect(state().items[0]).toMatchObject({ product_id: 1, quantity: 3 });
    expect(cartCount(state().items)).toBe(4);
    expect(cartSubtotal(state().items)).toBe(3 * 42000 + 19000);
  });

  it("updates the snapshot when the same product is added with a new price", () => {
    state().add(rice);
    state().add({ ...rice, unit_price_paisa: 40000 });
    expect(state().items[0]?.unit_price_paisa).toBe(40000);
  });

  it("caps quantity at the given max and at 100", () => {
    state().add(rice, 5, 3);
    expect(state().items[0]?.quantity).toBe(3);
    state().add(oil, 250);
    expect(state().items[1]?.quantity).toBe(MAX_QUANTITY);
  });

  it("increases, decreases (never below 1), sets and removes", () => {
    state().add(rice);
    state().increase(1);
    expect(state().items[0]?.quantity).toBe(2);
    state().decrease(1);
    state().decrease(1);
    expect(state().items[0]?.quantity).toBe(1);
    state().setQuantity(1, 150);
    expect(state().items[0]?.quantity).toBe(100);
    state().setQuantity(1, Number.NaN);
    expect(state().items[0]?.quantity).toBe(1);
    state().remove(1);
    expect(state().items).toHaveLength(0);
  });

  it("syncs product data from the server", () => {
    state().add(rice);
    state().syncProduct(1, { unit_price_paisa: 41000, name: "Rice (new)" });
    expect(state().items[0]).toMatchObject({ product_id: 1, unit_price_paisa: 41000, name: "Rice (new)", quantity: 1 });
  });

  it("persists items and district to localStorage", () => {
    state().add(oil, 2);
    state().setDistrict("Dhaka");
    const raw = window.localStorage.getItem("bdshop-cart");
    expect(raw).not.toBeNull();
    const saved = JSON.parse(raw ?? "{}") as { state: { items: unknown[]; district: string } };
    expect(saved.state.items).toHaveLength(1);
    expect(saved.state.district).toBe("Dhaka");
  });

  it("rehydrates from localStorage", async () => {
    window.localStorage.setItem(
      "bdshop-cart",
      JSON.stringify({ state: { items: [{ ...rice, quantity: 4 }], district: "Sylhet" }, version: 1 }),
    );
    await useCartStore.persist.rehydrate();
    expect(state().items[0]).toMatchObject({ product_id: 1, quantity: 4 });
    expect(state().district).toBe("Sylhet");
  });
});
