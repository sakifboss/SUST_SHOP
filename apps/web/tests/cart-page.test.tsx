import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { CartView } from "@/components/store/CartView";
import { useCartStore } from "@/stores/cart";
import type { Quote } from "@/types/api";

import { renderWithIntl } from "./utils";

function mockQuote(quote: Quote) {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(JSON.stringify({ data: quote }), { status: 200, headers: { "Content-Type": "application/json" } }),
  );
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

const base = { slug: "x", image_url: null, regular_unit_price_paisa: null, line_total_paisa: 0 };

beforeEach(() => {
  const s = useCartStore.getState();
  s.clear();
  s.setDistrict(null);
  s.add({ product_id: 1, slug: "rice", name: "Rice", image_url: null, unit_price_paisa: 42000 }, 2);
  s.add({ product_id: 2, slug: "oil", name: "Oil", image_url: null, unit_price_paisa: 19000 }, 5);
  s.add({ product_id: 3, slug: "gone", name: "Gone", image_url: null, unit_price_paisa: 1000 }, 1);
  s.add({ product_id: 4, slug: "empty", name: "Empty", image_url: null, unit_price_paisa: 1000 }, 1);
});

afterEach(() => vi.unstubAllGlobals());

const problemQuote: Quote = {
  items: [
    { ...base, product_id: 1, name: "Rice", unit_price_paisa: 40000, regular_unit_price_paisa: 45000, quantity: 2, line_total_paisa: 80000, problem: null },
    { ...base, product_id: 2, name: "Oil", unit_price_paisa: 19000, quantity: 5, problem: "INSUFFICIENT_STOCK", available_quantity: 2 },
    { ...base, product_id: 3, name: null, slug: null, unit_price_paisa: null, quantity: 1, problem: "UNAVAILABLE" },
    { ...base, product_id: 4, name: "Empty", unit_price_paisa: 1000, quantity: 1, problem: "OUT_OF_STOCK" },
  ],
  subtotal_paisa: 80000,
  district: null,
  delivery_charge_paisa: null,
  total_paisa: null,
  has_problems: true,
  store_open: true,
};

describe("cart page", () => {
  it("sends only ids and quantities to the quote endpoint", async () => {
    const fetchMock = mockQuote(problemQuote);
    renderWithIntl(<CartView />);
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/checkout/quote");
    expect(JSON.parse(init.body as string)).toEqual({
      items: [
        { product_id: 1, quantity: 2 },
        { product_id: 2, quantity: 5 },
        { product_id: 3, quantity: 1 },
        { product_id: 4, quantity: 1 },
      ],
      district: null,
    });
  });

  it("renders every problem with a fix action and blocks checkout", async () => {
    mockQuote(problemQuote);
    renderWithIntl(<CartView />);

    const oil = await screen.findByTestId("cart-line-2");
    expect(await within(oil).findByText("Only 2 left in stock.")).toBeInTheDocument();
    expect(within(screen.getByTestId("cart-line-3")).getByText("This product is no longer available.")).toBeInTheDocument();
    expect(within(screen.getByTestId("cart-line-4")).getByText("This product is out of stock.")).toBeInTheDocument();
    const rice = screen.getByTestId("cart-line-1");
    expect(within(rice).getByText("Price changed from ৳420.00 to ৳400.00.")).toBeInTheDocument();

    expect(screen.getByRole("button", { name: "Proceed to checkout" })).toBeDisabled();
    expect(screen.getByText("Please fix the items marked above before checkout.")).toBeInTheDocument();
    expect(screen.getByTestId("summary-subtotal")).toHaveTextContent("৳800.00");

    // Fix actions update the cart.
    fireEvent.click(within(oil).getByRole("button", { name: "Change to 2" }));
    expect(useCartStore.getState().items.find((i) => i.product_id === 2)?.quantity).toBe(2);
    fireEvent.click(within(screen.getByTestId("cart-line-3")).getByRole("button", { name: "Remove" }));
    expect(useCartStore.getState().items.some((i) => i.product_id === 3)).toBe(false);
    fireEvent.click(within(rice).getByRole("button", { name: "Use new price" }));
    expect(useCartStore.getState().items.find((i) => i.product_id === 1)?.unit_price_paisa).toBe(40000);
  });

  it("enables checkout when the quote is clean and shows server totals", async () => {
    useCartStore.setState({ items: [{ product_id: 1, slug: "rice", name: "Rice", image_url: null, unit_price_paisa: 42000, quantity: 2 }], district: "Dhaka" });
    mockQuote({
      items: [{ ...base, product_id: 1, name: "Rice", unit_price_paisa: 42000, quantity: 2, line_total_paisa: 84000, problem: null }],
      subtotal_paisa: 84000,
      district: "Dhaka",
      delivery_charge_paisa: 6000,
      total_paisa: 90000,
      has_problems: false,
      store_open: true,
    });
    renderWithIntl(<CartView />);
    const link = await screen.findByRole("link", { name: "Proceed to checkout" });
    expect(link).toHaveAttribute("href", "/checkout");
    expect(screen.getByTestId("summary-delivery")).toHaveTextContent("৳60.00");
    expect(screen.getByTestId("summary-total")).toHaveTextContent("৳900.00");
  });

  it("blocks checkout when the store is closed", async () => {
    useCartStore.setState({ items: [{ product_id: 1, slug: "rice", name: "Rice", image_url: null, unit_price_paisa: 42000, quantity: 1 }] });
    mockQuote({
      items: [{ ...base, product_id: 1, name: "Rice", unit_price_paisa: 42000, quantity: 1, line_total_paisa: 42000, problem: null }],
      subtotal_paisa: 42000,
      district: null,
      delivery_charge_paisa: null,
      total_paisa: null,
      has_problems: false,
      store_open: false,
    });
    renderWithIntl(<CartView />);
    expect(await screen.findByText("The store is closed. Checkout is paused.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Proceed to checkout" })).toBeDisabled();
  });

  it("shows the empty state", () => {
    useCartStore.getState().clear();
    renderWithIntl(<CartView />);
    expect(screen.getByText("Your cart is empty")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Continue shopping" })).toHaveAttribute("href", "/products");
  });
});
